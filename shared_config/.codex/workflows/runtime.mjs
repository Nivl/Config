// Shared plumbing for the Codex workflow engines: data loading, the leaf launcher, the schema
// check, the concurrency cap and the timeout. shared_config/.agents/workflows/CONTRACT.md is the
// contract both engines answer to.
//
// MELVIN_WORKFLOW_FAKE_LEAF is the test seam, honored only with MELVIN_WORKFLOW_TEST=1 also set. When it names an executable, each leaf runs it with
// the label, leaf type, model and effort as arguments and the prompt on stdin, and parses what it
// prints. Real and faked results both go through the same schema check, timeout and cap.

import { spawn, execFileSync } from 'node:child_process'
import { existsSync, readFileSync, realpathSync, rmSync } from 'node:fs'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { homedir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'

// Row U1 of docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md runs every Codex agent on this model.
export const CODEX_MODEL = 'gpt-6.2-sol'

// The Codex limit on concurrent workers. More than this and launches queue or fail.
export const MAX_CONCURRENT_LEAVES = 20

// Set on every leaf's environment. run.mjs refuses to start a batch when it sees it, since a leaf
// that launched a batch would nest the dispatch CONTRACT.md forbids.
export const LEAF_ENV = 'MELVIN_CODEX_LEAF'

/** Returns shared_config, found from this file's real path or else under ~/.melvin/config. */
export function configRoot() {
  // realpath follows a symlinked install in ~/.codex back into the repo. A copied install has no
  // data beside it, so it falls back to the checkout.
  const root = resolve(dirname(realpathSync(fileURLToPath(import.meta.url))), '..', '..')
  if (existsSync(join(root, '.agents', 'workflows'))) return root
  return join(homedir(), '.melvin', 'config', 'shared_config')
}

/** Returns a template file's text minus its one trailing newline. */
export function readTemplate(path) {
  const text = readFileSync(path, 'utf8')
  return text.endsWith('\n') ? text.slice(0, -1) : text
}

/** Returns a JSON data file's parsed content. */
export function readJson(path) {
  return JSON.parse(readFileSync(path, 'utf8'))
}

/** Replaces every {{NAME}} in one pass. A placeholder with no value throws. */
export function fill(template, values) {
  return template.replace(/\{\{([A-Z_]+)\}\}/g, (_, name) => {
    if (!Object.hasOwn(values, name)) throw new Error(`no value for {{${name}}}`)
    return values[name]
  })
}

/** Returns the developer_instructions, model and effort of a generated agent .toml, or null. */
export function readAgentToml(name) {
  const path = join(configRoot(), '.codex', 'agents', `${name}.toml`)
  if (!existsSync(path)) return null
  const out = {}
  // The generator writes each of these keys as one line holding a TOML basic string, whose escapes
  // are the JSON ones, so JSON.parse reads it. A hand-edited multi-line string would read as missing.
  for (const line of readFileSync(path, 'utf8').split('\n')) {
    const m = /^(developer_instructions|model|model_reasoning_effort) = (".*")$/.exec(line)
    if (m) out[m[1]] = JSON.parse(m[2])
  }
  return typeof out.developer_instructions === 'string' ? out : null
}

const TYPES = {
  string: (v) => typeof v === 'string',
  // JSON has one number type, so 90.0 is an integer here as it is to the Claude engine.
  integer: (v) => Number.isInteger(v),
  number: (v) => typeof v === 'number' && Number.isFinite(v),
  boolean: (v) => typeof v === 'boolean',
  object: (v) => v !== null && typeof v === 'object' && !Array.isArray(v),
  array: (v) => Array.isArray(v),
  null: (v) => v === null,
}

/** Checks a value against the JSON Schema subset the data files use. */
export function conforms(value, schema) {
  if (schema.type !== undefined) {
    const types = Array.isArray(schema.type) ? schema.type : [schema.type]
    if (!types.some((t) => TYPES[t](value))) return false
  }
  if (schema.enum && !schema.enum.includes(value)) return false
  if (TYPES.object(value)) {
    if ((schema.required || []).some((k) => !Object.hasOwn(value, k))) return false
    for (const [k, sub] of Object.entries(schema.properties || {})) {
      if (Object.hasOwn(value, k) && !conforms(value[k], sub)) return false
    }
  }
  if (Array.isArray(value) && schema.items && !value.every((v) => conforms(v, schema.items))) return false
  if (TYPES.number(value)) {
    if (schema.minimum !== undefined && value < schema.minimum) return false
    if (schema.maximum !== undefined && value > schema.maximum) return false
  }
  return true
}

/** Rewrites a schema into the strict form --output-schema takes. */
export function schemaForCodex(schema) {
  if (!schema.type && schema.enum?.every((value) => typeof value === 'string')) {
    return { ...schema, type: 'string' }
  }
  if (schema.type === 'object') {
    const required = new Set(schema.required ?? [])
    const properties = Object.fromEntries(
      Object.entries(schema.properties ?? {}).map(([key, child]) => {
        const value = schemaForCodex(child)
        return [key, required.has(key) ? value : { anyOf: [value, { type: 'null' }] }]
      }),
    )
    return { ...schema, properties, required: Object.keys(properties), additionalProperties: false }
  }
  if (schema.type === 'array') return { ...schema, items: schemaForCodex(schema.items) }
  return schema
}

/**
 * Undoes schemaForCodex's optional-as-null rewrite. The strict schema makes Codex write every
 * optional key, as null when it has nothing. CONTRACT.md tells absent from null apart, so a null
 * the original schema does not allow becomes absent again. A null it allows is kept.
 */
export function fromCodex(value, schema) {
  if (Array.isArray(value)) return schema.items ? value.map((v) => fromCodex(v, schema.items)) : value
  if (!TYPES.object(value) || !schema.properties) return value
  const required = new Set(schema.required ?? [])
  const out = {}
  for (const [k, v] of Object.entries(value)) {
    const sub = schema.properties[k]
    if (v === null && sub && !required.has(k) && !conforms(null, sub)) continue
    out[k] = sub ? fromCodex(v, sub) : v
  }
  return out
}

/** Returns args[name] as seconds, or the default with a log line when it is not a number. */
export function timeoutArg(args, name, fallback, log) {
  const raw = args[name]
  if (raw === undefined || raw === null) return fallback
  const value = typeof raw === 'number' || typeof raw === 'string' ? Number(raw) : NaN
  if (!Number.isFinite(value) || (typeof raw === 'string' && !raw.trim())) {
    log(`${name}=${JSON.stringify(raw)} is not a number, using the default ${fallback.toFixed(0)}s`)
    return fallback
  }
  return value
}

/** Returns a limiter that runs at most `limit` tasks at once, in arrival order. */
export function createLimiter(limit) {
  let active = 0
  const waiting = []
  const release = () => {
    active -= 1
    const next = waiting.shift()
    if (next) next()
  }
  return async (task) => {
    if (active >= limit) await new Promise((r) => waiting.push(r))
    active += 1
    try {
      return await task()
    } finally {
      release()
    }
  }
}

/** Awaits every thunk at once and returns the results in order. This is the stage barrier. */
export const parallel = (thunks) => Promise.all(thunks.map((t) => t()))

const detached = process.platform !== 'win32'

/**
 * Kills a leaf's whole process group, so a helper it started cannot outlive it. Returns the error
 * when the kill failed for a reason other than the group being gone, and never throws, because a
 * throw from a timer or an exit handler would crash the runner and orphan the other leaves.
 */
function killGroup(child) {
  if (!child.pid) return null
  try {
    if (detached) process.kill(-child.pid, 'SIGKILL')
    else child.kill('SIGKILL')
  } catch (error) {
    if (error.code !== 'ESRCH') return error
  }
  return null
}

// Leaves still running and their scratch dirs. The leaves are detached, so a runner killed by a
// signal would leave them running and their dirs behind without this.
const liveChildren = new Set()
const liveDirs = new Set()
let cleanupInstalled = false

/** Kills every live leaf group and removes every live scratch dir. Safe to call more than once. */
function cleanupLive() {
  // A failed kill here has nobody left to report to, and the process is exiting anyway.
  for (const child of liveChildren) killGroup(child)
  liveChildren.clear()
  for (const dir of liveDirs) rmSync(dir, { recursive: true, force: true })
  liveDirs.clear()
}

/** Installs the exit and signal handlers once per process. */
function installCleanup() {
  if (cleanupInstalled) return
  cleanupInstalled = true
  process.on('exit', cleanupLive)
  // A handler replaces the default exit on these signals, so it has to exit itself.
  process.on('SIGINT', () => {
    cleanupLive()
    process.exit(130)
  })
  process.on('SIGTERM', () => {
    cleanupLive()
    process.exit(143)
  })
}

/**
 * Runs one leaf process with the prompt on stdin. Resolves to { code, stdout, stderr, timedOut }.
 * The leaf is started in its own process group. The group is killed once, on a timeout or when the
 * leader exits, and never after that, since a reaped leader's id can be reused.
 */
function execute(command, argv, prompt, timeoutMs, onLine, log) {
  return new Promise((resolveRun) => {
    const child = spawn(command, argv, {
      detached,
      env: { ...process.env, [LEAF_ENV]: '1' },
      stdio: ['pipe', 'pipe', 'pipe'],
    })
    liveChildren.add(child)
    let stdout = ''
    let stderr = ''
    let timedOut = false
    let spawnError = null
    let exitCode = null
    let killed = false
    const killOnce = () => {
      if (killed) return
      killed = true
      liveChildren.delete(child)
      const error = killGroup(child)
      if (error) log(`could not kill leaf process group ${child.pid}: ${error.code || error.message}`)
    }
    const timer = timeoutMs > 0 ? setTimeout(() => {
      timedOut = true
      killOnce()
    }, timeoutMs) : null
    createInterface({ input: child.stdout, crlfDelay: Infinity }).on('line', (line) => {
      stdout += line + '\n'
      if (onLine) onLine(line)
    })
    child.stderr.setEncoding('utf8').on('data', (d) => {
      stderr = (stderr + d).slice(-3000)
    })
    child.stdin.on('error', () => {})
    child.on('error', (error) => {
      spawnError = error
    })
    child.on('exit', (code) => {
      // The leader is done, so its result stands. A helper still holding stdout would otherwise
      // keep 'close' from firing until the timer turned a good result into a timeout.
      exitCode = code
      if (timer) clearTimeout(timer)
      killOnce()
    })
    child.on('close', (code) => {
      if (timer) clearTimeout(timer)
      liveChildren.delete(child)
      resolveRun({ code: exitCode ?? code, stdout, stderr: spawnError ? spawnError.message : stderr, timedOut })
    })
    child.stdin.end(prompt)
  })
}

// Read access the leaves never get. ~/.codex is denied whole so its login state is never in reach,
// and ~/.claude and ~/.gemini hold the other agents' login state.
const DENIED_HOME_PATHS = [
  '~/.aws', '~/.config', '~/.docker', '~/.gnupg', '~/.kube', '~/.netrc', '~/.ssh', '~/.codex',
  '~/.claude', '~/.gemini', '~/.melvin/config/shared_config/.emacs.d/elpa',
]
const DENIED_CHECKOUT_PATTERNS = [
  '.env', '*.env', '.env.*', 'id_rsa', 'id_dsa', 'id_ecdsa', 'id_ed25519',
  '.netrc', '.pgpass', '.git-credentials', 'credentials.json', '*service-account*.json',
  '*.pem', '*.key', '*.p12', '*.pfx', '*.p8',
]

/** Returns the absolute git common dir for cwd, or null outside a repository. */
function gitCommonDir(cwd) {
  try {
    const out = execFileSync('git', ['rev-parse', '--path-format=absolute', '--git-common-dir'], {
      cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'],
    })
    return realpathSync(out.trimEnd())
  } catch {
    return null
  }
}

/**
 * Returns the codex exec argv for one leaf. The workspace is read-only, the secret paths are denied
 * and the network is off for every leaf. `readDirs` adds read access to directories outside the
 * checkout, such as a caller's prefetch dir. `--ignore-rules` skips the execpolicy `.rules` files.
 * A leaf has no approver, so a prompt rule there blocks the command.
 * The approval policy is set with `-c` because a live `codex exec` run ignored the top-level `-a`.
 */
export function codexArgs({ cwd, schemaFile, finalFile, model, effort, readDirs = [] }) {
  const workspaceRules = [
    '"." = "read"',
    ...DENIED_CHECKOUT_PATTERNS.flatMap((p) => [p, `**/${p}`].map((path) => `${JSON.stringify(path)} = "deny"`)),
  ]
  const denied = [...DENIED_HOME_PATHS]
  if (process.env.CODEX_HOME) denied.push(resolve(process.env.CODEX_HOME))
  const filesystem = [
    'glob_scan_max_depth = 12',
    '":minimal" = "read"',
    `":workspace_roots" = { ${workspaceRules.join(', ')} }`,
    ...[...new Set(denied)].map((path) => `${JSON.stringify(path)} = "deny"`),
  ]
  for (const dir of readDirs) filesystem.push(`${JSON.stringify(dir)} = "read"`)
  const gitDir = gitCommonDir(cwd)
  // A worktree's git metadata sits outside the checkout, and git cannot read history without it.
  if (gitDir && gitDir !== cwd && !gitDir.startsWith(cwd + '/')) filesystem.push(`${JSON.stringify(gitDir)} = "read"`)
  const profile = `{ filesystem = { ${filesystem.join(', ')} }, network = { enabled = false } }`
  return [
    '-a', 'never', 'exec', '--ignore-user-config', '--ignore-rules', '--skip-git-repo-check', '--ephemeral',
    '-c', 'approval_policy = "never"',
    '-c', 'default_permissions = "melvin-leaf"',
    '-c', `permissions.melvin-leaf = ${profile}`,
    '-c', 'shell_environment_policy.inherit = "core"',
    // inherit = "core" drops LEAF_ENV from the leaf's shell, and run.mjs's nested-batch check reads it.
    // The profile denies ~/.gitconfig, and git exits when it cannot read its global config.
    '-c', `shell_environment_policy.set = { ${LEAF_ENV} = "1", GIT_CONFIG_GLOBAL = "/dev/null" }`,
    '-c', 'shell_environment_policy.ignore_default_excludes = false',
    '-c', 'shell_environment_policy.experimental_use_profile = false',
    '-c', `projects = { ${JSON.stringify(cwd)} = { trust_level = "untrusted" } }`,
    '-c', 'agents.enabled=false', '-c', `model_reasoning_effort=${JSON.stringify(effort)}`,
    '-C', cwd, '--json', '--output-schema', schemaFile, '--output-last-message', finalFile,
    '--model', model, '-',
  ]
}

/** Reads the codex --json event stream for the thread id and the last completed turn's usage. */
function eventCollector() {
  const state = { threadId: null, usage: null, completed: false }
  const push = (line) => {
    let event
    try {
      event = JSON.parse(line)
    } catch {
      return
    }
    if (!event || typeof event !== 'object') return
    if (event.type === 'thread.started') state.threadId = event.thread_id ?? null
    if (event.type === 'turn.started') {
      state.completed = false
      state.usage = null
    }
    if (event.type === 'turn.completed') {
      state.usage = event.usage ?? null
      state.completed = true
    }
    if (event.type === 'turn.failed' || event.type === 'error') state.completed = false
  }
  return { push, state }
}

/** Runs one real codex exec leaf. Resolves to { output, threadId, usage, error }. */
async function runCodexLeaf(prompt, { schema, cwd, model, effort, readDirs, timeoutMs, log }) {
  const dir = await mkdtemp('/tmp/codex-leaf-')
  liveDirs.add(dir)
  try {
    const strict = schemaForCodex(schema)
    const schemaFile = join(dir, 'schema.json')
    const finalFile = join(dir, 'final.json')
    await writeFile(schemaFile, JSON.stringify(strict))
    const events = eventCollector()
    const run = await execute('codex', codexArgs({ cwd, schemaFile, finalFile, model, effort, readDirs }), prompt, timeoutMs, events.push, log)
    const base = { threadId: events.state.threadId, usage: events.state.usage }
    if (run.timedOut) return { ...base, output: null, timedOut: true }
    if (run.code !== 0) return { ...base, output: null, error: run.stderr.trim() || `codex exited with status ${run.code}` }
    if (!events.state.completed) return { ...base, output: null, error: 'codex reported no completed turn' }
    let text
    try {
      text = await readFile(finalFile, 'utf8')
    } catch {
      return { ...base, output: null, error: 'codex wrote no final message' }
    }
    try {
      return { ...base, output: fromCodex(JSON.parse(text), schema) }
    } catch {
      return { ...base, output: null, error: 'codex wrote a final message that is not JSON' }
    }
  } finally {
    await rm(dir, { recursive: true, force: true })
    liveDirs.delete(dir)
  }
}

/** Runs the test leaf. Resolves to { output, timedOut } like runCodexLeaf. */
async function runFakeLeaf(command, prompt, { label, leafType, model, effort, timeoutMs, log }) {
  const run = await execute(command, [label, leafType, model, effort], prompt, timeoutMs, null, log)
  if (run.timedOut) return { output: null, timedOut: true, threadId: null, usage: null }
  if (run.code !== 0 || !run.stdout.trim()) return { output: null, threadId: null, usage: null }
  try {
    return { output: JSON.parse(run.stdout), threadId: null, usage: null }
  } catch {
    return { output: null, threadId: null, usage: null }
  }
}

/**
 * Returns the leaf launcher one engine run uses. leaf() resolves to the result, or to null when the
 * leaf died, timed out or broke its schema. It never rejects, because one rejection would end the
 * whole stage barrier. Every attempt adds a row to `usage`, which run.mjs returns for the caller's
 * usage lines.
 */
export function createLeafRunner({ log, timeoutS, cwd = process.cwd(), limit = MAX_CONCURRENT_LEAVES }) {
  let fake = process.env.MELVIN_WORKFLOW_FAKE_LEAF
  if (fake && process.env.MELVIN_WORKFLOW_TEST !== '1') {
    log('MELVIN_WORKFLOW_FAKE_LEAF is set without MELVIN_WORKFLOW_TEST=1, ignoring it')
    fake = ''
  }
  if (fake) log('MELVIN_WORKFLOW_FAKE_LEAF is set, leaves are faked')
  installCleanup()
  const limited = createLimiter(limit)
  const realCwd = realpathSync(cwd)
  const usage = []
  const timeoutMs = timeoutS > 0 ? timeoutS * 1000 : 0
  const leaf = (prompt, schema, { label, leafType = 'default', model = CODEX_MODEL, effort = 'medium', readDirs = [], row = {} }) =>
    limited(async () => {
      const opts = { schema, cwd: realCwd, label, leafType, model, effort, readDirs, timeoutMs, log }
      let r
      try {
        r = fake ? await runFakeLeaf(fake, prompt, opts) : await runCodexLeaf(prompt, opts)
      } catch (error) {
        r = { output: null, error: error.message, threadId: null, usage: null }
      }
      let output = r.output ?? null
      if (r.timedOut) log(`${label} timed out after ${timeoutS.toFixed(0)}s`)
      else if (r.error) log(`${label} failed: ${r.error}`)
      if (output !== null && !conforms(output, schema)) {
        log(`${label} returned output that fails its schema`)
        output = null
      }
      usage.push({
        label, ...row, model, effort, thread_id: r.threadId ?? null,
        input_tokens: r.usage?.input_tokens ?? null,
        cached_input_tokens: r.usage?.cached_input_tokens ?? null,
        output_tokens: r.usage?.output_tokens ?? null,
        complete: output !== null,
      })
      return output
    })
  return { leaf, usage }
}
