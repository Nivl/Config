// Entry point for the Codex workflow engines.
//
//   node ~/.codex/workflows/run.mjs <review-roles|work-on-validate> --args <json-file> --out <json-file>
//
// Reads the batch's args from --args, runs the engine, and writes the CONTRACT.md output to --out,
// with one more key, `usage`, which lists one row per leaf attempt. Codex has no transcript pricer,
// so the review-and-fix Codex page builds its usage lines from those rows. Progress lines go to
// stderr. Leaves run in the current directory, read-only.

import { writeFile, readFile } from 'node:fs/promises'
import { LEAF_ENV } from './runtime.mjs'
import { runReview } from './review-roles.mjs'
import { runValidation } from './work-on-validate.mjs'

const ENGINES = { 'review-roles': runReview, 'work-on-validate': runValidation }
const USAGE = 'usage: node run.mjs <review-roles|work-on-validate> --args <json-file> --out <json-file>'

/** Parses argv into the batch name and the two file paths, or throws the usage line. */
function parseArgv(argv) {
  const [name, ...rest] = argv
  const files = {}
  for (let i = 0; i < rest.length; i += 2) {
    if (!['--args', '--out'].includes(rest[i]) || rest[i + 1] === undefined) throw new Error(USAGE)
    files[rest[i].slice(2)] = rest[i + 1]
  }
  if (!Object.hasOwn(ENGINES, name ?? '') || !files.args || !files.out) throw new Error(USAGE)
  return { name, ...files }
}

/** Runs one batch from the command line. */
async function main() {
  if (process.env[LEAF_ENV]) {
    throw new Error('this process is a workflow leaf, and a leaf never starts a batch. Run the batch from the primary session.')
  }
  const { name, args: argsFile, out } = parseArgv(process.argv.slice(2))
  const args = JSON.parse(await readFile(argsFile, 'utf8'))
  const log = (line) => console.error(line)
  const phase = (title) => console.error(`phase: ${title}`)
  const { output, usage } = await ENGINES[name](args, { log, phase })
  await writeFile(out, JSON.stringify({ ...output, usage }, null, 2) + '\n')
}

main().catch((error) => {
  console.error(error.message)
  process.exitCode = 1
})
