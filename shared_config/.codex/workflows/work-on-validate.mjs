// The work-on-validate batch for Codex. Investigate, Refute, Critique and Synthesize, as
// shared_config/.agents/workflows/CONTRACT.md states them. Every prompt, brief, rules block, schema,
// cap and priority comes from shared_config/.agents/workflows/work-on-validate/, and nothing here
// restates them.
//
// The six reducers below are Claude's, copied as written, because CONTRACT.md has engines port
// tallyVotes and its neighbours unchanged. tests/codex_workflows_test.sh runs the PROBE cases of
// tests/work_on_validation_test.sh against these exports and requires the same lines.
//
// What differs from Claude's engine, per the Codex references page:
// - Every stage runs on CODEX_MODEL at the effort in STAGES.
// - Each leaf has a time limit, args.agent_timeout_s (900 by default). A timeout is a dead agent.
// - A refute pass with nothing to attack starts no skeptics. CONTRACT.md allows it.
// - Network stays off for every leaf, so a telemetry probe reports Datadog or Amplitude as
//   unavailable. Row U2 of docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md gave the network to review roles 4 and 10 only.

import { join } from 'node:path'
import { CODEX_MODEL, configRoot, createLeafRunner, fill, parallel, readJson, readTemplate, timeoutArg } from './runtime.mjs'

const DATA_DIR = join(configRoot(), '.agents', 'workflows', 'work-on-validate')
const C = readJson(join(DATA_DIR, 'constants.json'))
const S = readJson(join(DATA_DIR, 'schemas.json'))
const T = (rel) => readTemplate(join(DATA_DIR, rel))

const REFUTE_PRIORITY = C.REFUTE_PRIORITY
const MAX_REFUTED = C.MAX_REFUTED
const MAX_GATE_REFUTED = C.MAX_GATE_REFUTED
const SKEPTICS = C.SKEPTICS
const DEFAULT_AGENT_TIMEOUT_S = 900

// The effort of each stage, mapped from the Claude tiers VALIDATION.md pins.
const STAGES = {
  lens: 'medium',
  telemetry: 'low',
  triage: 'high',
  skeptic: 'medium',
  critic: 'high',
  synthesize: 'xhigh',
}

// ---------------------------------------------------------------------------------------------
// Reducers, as written in Claude's engine.

export function roundRobin(queues) {
  const total = queues.reduce((sum, q) => sum + q.length, 0)
  const ordered = []
  let round = 0
  while (ordered.length < total) {
    let movedAny = false
    for (const q of queues) {
      if (q.length > round) {
        ordered.push(q[round])
        movedAny = true
      }
    }
    if (!movedAny) break
    round += 1
  }
  return ordered
}

export function selectForRefutation(critical, cap) {
  const seen = new Map()
  const duplicates = []
  for (const f of critical) {
    const key = [
      (f.claim || '').trim().toLowerCase(),
      (f.locator || '').trim().toLowerCase(),
      (f.status || '').trim().toLowerCase(),
    ].join('::')
    if (seen.has(key)) {
      duplicates.push(f)
      const kept = seen.get(key)
      kept.also_reported_by = [...(kept.also_reported_by || []), f.lens]
      continue
    }
    seen.set(key, f)
  }

  const byClaim = new Map()
  for (const f of seen.values()) {
    const ck = `${(f.claim || '').trim().toLowerCase()}::${(f.locator || '').trim().toLowerCase()}`
    byClaim.set(ck, [...(byClaim.get(ck) || []), f])
  }
  for (const group of byClaim.values()) {
    if (group.length > 1) {
      for (const f of group) {
        f.contradicted_by = group.filter((g) => g !== f).map((g) => ({ lens: g.lens, status: g.status }))
      }
    }
  }

  const bySource = new Map()
  for (const f of seen.values()) {
    if (!bySource.has(f.lens)) bySource.set(f.lens, [])
    bySource.get(f.lens).push(f)
  }

  const rank = (lens) => {
    const i = REFUTE_PRIORITY.indexOf(lens)
    return i === -1 ? REFUTE_PRIORITY.length : i
  }
  const queues = [...bySource.entries()]
    .sort((a, b) => rank(a[0]) - rank(b[0]))
    .map(([, findings]) => findings)
  const ordered = roundRobin(queues)

  return { selected: ordered.slice(0, cap), deferred: ordered.slice(cap), duplicates }
}

export function composeStanding(allFindings, toRefute, duplicates, tallied, tallyLost, deferred) {
  const accountedFor = new Set([...toRefute, ...duplicates])
  const deferredSet = new Set(deferred || [])
  return [
    ...allFindings
      .filter((f) => !accountedFor.has(f))
      .map((f) => ({
        ...f,
        refutationRan: false,
        whyUnrefuted: !f.verdict_critical
          ? 'not-verdict-critical'
          : deferredSet.has(f)
            ? 'budget-exhausted'
            : 'unaccounted',
      })),
    ...tallied.filter((f) => f.survived),
    ...tallyLost,
  ]
}

export function orderGateFindings(gateCritical) {
  const bySource = new Map()
  for (const f of gateCritical) {
    if (!bySource.has(f.lens)) bySource.set(f.lens, [])
    bySource.get(f.lens).push(f)
  }
  return roundRobin([...bySource.values()])
}

export function composeGateStanding(allGateFindings, toRefute, tallied, tallyLost, deferred) {
  const accountedFor = new Set(toRefute)
  const deferredSet = new Set(deferred || [])
  return [
    ...allGateFindings
      .filter((f) => !accountedFor.has(f))
      .map((f) => ({
        ...f,
        refutationRan: false,
        whyUnrefuted: !f.gate_critical
          ? 'argues-for-fixing'
          : deferredSet.has(f)
            ? 'gate-budget-exhausted'
            : 'unaccounted',
      })),
    ...tallied.filter((f) => f.survived),
    ...tallyLost,
  ]
}

export function tallyVotes(finding, votes, expectedPanel) {
  const live = votes.filter((v) => v && !v.undecided)
  const kills = live.filter((v) => v.refuted).length
  const panelShort = live.length < expectedPanel
  const unanimousKill = !panelShort && live.length > 0 && kills === live.length
  return {
    ...finding,
    refutationRan: live.length > 0,
    ...(live.length === 0 ? { whyUnrefuted: 'panel-failed' } : {}),
    voteSummary: live.map((v) => ({ refuted: !!v.refuted, counter_locator: v.counter_locator })),
    survived: !unanimousKill,
    contested: !panelShort && kills > 0 && kills < live.length,
    panelShort,
    votes: live,
  }
}

const forPrompt = (findings) => findings.map(({ votes, ...rest }) => rest)
const J = (value) => JSON.stringify(value, null, 2)

// ---------------------------------------------------------------------------------------------
// The run.

/** Runs the batch and returns the CONTRACT.md output plus the per-attempt usage rows. */
export async function runValidation(args, { log, phase = () => {} }) {
  const { leaf, usage } = createLeafRunner({ log, timeoutS: timeoutArg(args, 'agent_timeout_s', DEFAULT_AGENT_TIMEOUT_S, log) })
  const run = (prompt, schema, label, stage) => leaf(prompt, schema, { label, model: CODEX_MODEL, effort: STAGES[stage] })

  const UNTRUSTED = T('untrusted.md')
  const TAKEOVER = args.takeover ? fill(T('takeover.md'), { BASELINE: `${args.takeover.baseline}` }) : ''
  const RULES = fill(T('rules.md'), { UNTRUSTED, TAKEOVER })
  const TELEMETRY_RULES = fill(T('telemetry-rules.md'), { UNTRUSTED })
  const TRIAGE_RULES = fill(T('triage-rules.md'), { UNTRUSTED, TAKEOVER })

  const context = (obj) => fill(C.CONTEXT, { ARGS_JSON: J(obj) })
  const withoutRawLogs = (why) => {
    const repo = { ...(args.repo || {}) }
    for (const [field, note] of Object.entries(C.OMITTED)) repo[field] = fill(note, { WHY: why })
    return context({ ...args, repo })
  }
  const CONTEXT = context(args)
  const SKEPTIC_CONTEXT = withoutRawLogs(C.SKEPTIC_CONTEXT_WHY)
  const SYNTHESIS_CONTEXT = withoutRawLogs(C.SYNTHESIS_CONTEXT_WHY)

  const enabledBy = (path) => !!path.split('.').reduce((v, part) => (v && typeof v === 'object' ? v[part] : undefined), args)
  const LENSES = C.LENSES.map((key) => ({ key, ask: T(`lenses/${key}.md`) }))
  const TELEMETRY = C.TELEMETRY.map((t) => ({ key: t.key, enabled: enabledBy(t.enabled_by), brief: T(`telemetry/${t.key}.md`) }))
  const TRIAGE = C.TRIAGE.map((t) => ({ key: t.key, enabled: t.kinds.includes(args.kind), brief: T(`triage/${t.key}.md`) }))

  phase('Investigate')

  const probes = [
    ...LENSES.map((lens) => ({ kind: 'lens', key: lens.key, spec: lens })),
    ...TELEMETRY.filter((t) => t.enabled).map((t) => ({ kind: 'telemetry', key: t.key, spec: t })),
    ...TRIAGE.filter((t) => t.enabled).map((t) => ({ kind: 'triage', key: t.key, spec: t })),
  ]
  const enabledTelemetry = TELEMETRY.filter((t) => t.enabled).map((t) => t.key)
  const enabledTriage = TRIAGE.filter((t) => t.enabled).map((t) => t.key)
  log(`investigating with ${LENSES.length} code lenses, ${enabledTelemetry.length} telemetry probes${enabledTelemetry.length ? ` (${enabledTelemetry.join(', ')})` : ''}, and ${enabledTriage.length} triage agents${enabledTriage.length ? ` (${enabledTriage.join(', ')})` : ''}`)

  const raw = await parallel(
    probes.map((p) => () => {
      if (p.kind === 'lens') {
        const prompt = fill(T('prompts/lens.md'), { KEY: p.key, ASK: p.spec.ask, RULES, CONTEXT })
        return run(prompt, S.FINDING_SCHEMA, `lens:${p.key}`, 'lens')
      }
      if (p.kind === 'triage') {
        const prompt = fill(T('prompts/triage.md'), { BRIEF: p.spec.brief, RULES: TRIAGE_RULES, CONTEXT })
        return run(prompt, S.TRIAGE_SCHEMA, `triage:${p.key}`, 'triage')
      }
      const prompt = fill(T('prompts/telemetry.md'), { BRIEF: p.spec.brief, RULES: TELEMETRY_RULES, CONTEXT })
      return run(prompt, S.TELEMETRY_SCHEMA, `telemetry:${p.key}`, 'telemetry')
    }),
  )

  // Keyed by the probe this engine dispatched, never by the agent's own lens or source field.
  const reported = raw
    .map((r, i) => (r ? { ...r, probeKey: probes[i].key, probeKind: probes[i].kind } : null))
    .filter(Boolean)
  const telemetryResults = reported.filter((r) => r.probeKind === 'telemetry')

  const missing = probes.filter((p, i) => !raw[i]).map((p) => `${p.kind}:${p.key}`)
  if (missing.length) log(`probes that returned nothing: ${missing.join(', ')}`)

  const telemetryDown = telemetryResults.filter((t) => !t.available)
  if (telemetryDown.length) log(`telemetry unavailable: ${telemetryDown.map((t) => `${t.probeKey} (${t.unavailable_reason || 'no reason given'})`).join(', ')}`)

  const triageResults = reported.filter((r) => r.probeKind === 'triage')
  const allFindings = reported
    .filter((r) => r.probeKind !== 'triage')
    .flatMap((r) => (r.findings || []).map((f) => ({ ...f, lens: r.probeKey })))
  const critical = allFindings.filter((f) => f.verdict_critical)
  const allGateFindings = triageResults.flatMap((r) => (r.findings || []).map((f) => ({ ...f, lens: r.probeKey })))

  phase('Refute')

  const { selected: toRefute, deferred, duplicates } = selectForRefutation(critical, MAX_REFUTED)
  if (duplicates.length) log(`${duplicates.length} duplicate critical findings collapsed before refuting: ${duplicates.map((f) => `${f.lens}: ${f.claim}`).join(' | ')}`)
  if (deferred.length) log(`${critical.length} verdict-critical findings, budget is ${MAX_REFUTED}. Unrefuted: ${deferred.map((f) => `${f.lens}: ${f.claim}`).join(' | ')}`)

  const skepticPrompt = (template, itemKey, angle, findings) =>
    fill(T(template), {
      FINDINGS: findings
        .map((f, i) => fill(C[itemKey], { ID: `${i}`, CLAIM: `${f.claim}`, STATUS: `${f.status}`, LOCATOR: `${f.locator}`, REASONING: `${f.reasoning}` }))
        .join('\n\n'),
      ANGLE: angle,
      RULES,
      CONTEXT: SKEPTIC_CONTEXT,
    })

  const ballotsById = (batch) => new Map((batch?.ballots || []).map((b) => [b.finding_id, b]))

  // Both angles over the findings, one retry for an angle that came back short, then a tally per
  // finding. The retry numbers its subset from 0, so its ids map back to the original positions.
  const refutePass = async (findings, prefix, template, itemKey) => {
    if (!findings.length) return []
    const batch = (angle, subset, label) => run(skepticPrompt(template, itemKey, angle, subset), S.REFUTE_BATCH_SCHEMA, label, 'skeptic')
    const panels = await parallel(SKEPTICS.map((angle) => () => batch(angle, findings, `${prefix}:${angle}`)))
    const byAngle = panels.map(ballotsById)
    const missingFor = (i) => findings.map((_, fi) => fi).filter((fi) => !byAngle[i].has(fi))
    const shortAngles = SKEPTICS.map((_, i) => i).filter((i) => missingFor(i).length > 0)
    if (shortAngles.length) {
      log(`${prefix === 'gate-refute' ? 'gate refute retry' : 'refute retry'}: ${shortAngles.map((i) => `${SKEPTICS[i]} missing ${missingFor(i).length}`).join(', ')}`)
      const retries = await parallel(
        shortAngles.map((i) => async () => {
          const originalIds = missingFor(i)
          const out = await batch(SKEPTICS[i], originalIds.map((fi) => findings[fi]), `${prefix}-retry:${SKEPTICS[i]}`)
          return { i, ballots: (out?.ballots || []).map((b) => ({ ...b, finding_id: originalIds[b.finding_id] })) }
        }),
      )
      for (const r of retries) {
        for (const b of r.ballots) {
          if (b.finding_id !== undefined) byAngle[r.i].set(b.finding_id, b)
        }
      }
    }
    return findings.map((f, fi) => tallyVotes(f, SKEPTICS.map((_, i) => byAngle[i].get(fi)), SKEPTICS.length))
  }

  const tallied = await refutePass(toRefute, 'refute', 'prompts/refute.md', 'REFUTE_ITEM')
  const killed = tallied.filter((f) => !f.survived)
  const contested = tallied.filter((f) => f.contested)
  const shortPanel = tallied.filter((f) => f.panelShort)
  const tallyLost = []
  const unchallenged = [...shortPanel]

  if (killed.length) log(`refuted by the full panel and dropped: ${killed.map((f) => f.claim).join(' | ')}`)
  if (contested.length) log(`contested, kept and escalated: ${contested.map((f) => f.claim).join(' | ')}`)
  if (shortPanel.length) log(`kept without a full challenge, a skeptic did not report: ${shortPanel.map((f) => f.claim).join(' | ')}`)
  const deadPanel = tallied.filter((f) => !f.refutationRan)
  if (deadPanel.length) log(`whole panel failed, kept unchallenged: ${deadPanel.map((f) => f.claim).join(' | ')}`)

  const standing = composeStanding(allFindings, toRefute, duplicates, tallied, tallyLost, deferred)

  const gateCritical = allGateFindings.filter((f) => f.gate_critical)
  const gateOrdered = orderGateFindings(gateCritical)
  const gateToRefute = gateOrdered.slice(0, MAX_GATE_REFUTED)
  const gateDeferred = gateOrdered.slice(MAX_GATE_REFUTED)
  if (gateDeferred.length) log(`${gateCritical.length} dismissals, gate budget is ${MAX_GATE_REFUTED}. Unattacked: ${gateDeferred.map((f) => `${f.lens}: ${f.claim}`).join(' | ')}`)

  const gateTallied = await refutePass(gateToRefute, 'gate-refute', 'prompts/gate-refute.md', 'GATE_ITEM')
  const gateKilled = gateTallied.filter((f) => !f.survived)
  const gateContested = gateTallied.filter((f) => f.contested)
  const gateTallyLost = []
  const gateUnchallenged = gateTallied.filter((f) => f.panelShort || !f.refutationRan)

  if (gateKilled.length) log(`dismissals refuted and dropped: ${gateKilled.map((f) => f.claim).join(' | ')}`)
  if (gateContested.length) log(`dismissals contested, kept and escalated: ${gateContested.map((f) => f.claim).join(' | ')}`)
  if (gateUnchallenged.length) log(`dismissals kept without a full challenge: ${gateUnchallenged.map((f) => f.claim).join(' | ')}`)

  const gateStanding = composeGateStanding(allGateFindings, gateToRefute, gateTallied, gateTallyLost, gateDeferred)

  const gateCoverage = {
    triage_agents_enabled: enabledTriage,
    triage_agents_that_returned_nothing: missing.filter((m) => m.startsWith('triage:')),
    dismissals_never_attacked: gateDeferred.map((f) => f.claim),
    dismissals_kept_without_a_full_challenge: gateUnchallenged.map((f) => f.claim),
  }

  const triageLoe = triageResults.map((t) => ({ agent: t.probeKey, loe: t.loe })).filter((t) => t.loe)
  const allQuestions = [...reported.flatMap((r) => (r.questions || []).map((q) => ({ ...q, from: r.probeKey })))]

  const coverageGaps = {
    probes_that_returned_nothing: missing.filter((m) => !m.startsWith('triage:')),
    telemetry_unavailable: telemetryDown.map((t) => ({ source: t.probeKey, reason: t.unavailable_reason })),
    critical_findings_never_refuted: deferred.map((f) => f.claim),
    findings_kept_without_a_full_challenge: unchallenged.map((f) => f.claim),
  }

  phase('Critique')

  const critique = await run(
    fill(T('prompts/critic.md'), {
      COVERAGE_GAPS: J(coverageGaps),
      GATE_COVERAGE: J(gateCoverage),
      PROBE_OUTPUT: J({ findings: forPrompt(standing), questions: allQuestions, telemetry: telemetryResults, triage: forPrompt(gateStanding) }),
      RULES,
      CONTEXT,
    }),
    S.FINDING_SCHEMA,
    'completeness-critic',
    'critic',
  )

  if (!critique) log('completeness critique returned nothing. Synthesis runs without that pass, so treat its coverage_gaps as a floor rather than the full list.')

  const pooledQuestions = [
    ...allQuestions,
    ...((critique && critique.questions) || []).map((q) => ({ ...q, from: 'completeness-critic' })),
  ]
  const verdictGaps = { ...coverageGaps, ...gateCoverage, completeness_critique_ran: !!critique }

  phase('Synthesize')

  const verdict = await run(
    fill(T('prompts/synthesize.md'), {
      STANDING: J(forPrompt(standing)),
      GATE_STANDING: J(forPrompt(gateStanding)),
      TRIAGE_LOE: J(triageLoe),
      GATE_COVERAGE: J(gateCoverage),
      VERDICT_GAPS: J(verdictGaps),
      TELEMETRY: J(telemetryResults),
      CRITIQUE: J(critique),
      QUESTIONS: J(pooledQuestions),
      UNTRUSTED,
      TAKEOVER,
      CONTEXT: SYNTHESIS_CONTEXT,
    }),
    S.VERDICT_SCHEMA,
    'synthesize-verdict',
    'synthesize',
  )

  if (!verdict) log('synthesis returned nothing. Re-run before acting on any verdict.')

  const unearned = pooledQuestions.filter((q) => !q.searched || q.searched.length === 0)
  if (unearned.length) log(`questions asked without searching first: ${unearned.map((q) => `${q.from}: ${q.question}`).join(' | ')}`)

  return {
    output: {
      verdict,
      findings: standing,
      telemetry: telemetryResults,
      telemetry_unavailable: telemetryDown.map((t) => ({ source: t.probeKey, reason: t.unavailable_reason })),
      refuted: killed.map((f) => ({ claim: f.claim, votes: f.votes })),
      contested: contested.map((f) => ({ claim: f.claim, votes: f.votes })),
      kept_unchallenged: unchallenged.map((f) => ({ claim: f.claim, lens: f.lens, votes: f.votes })),
      probes_missing: missing,
      unrefuted_critical: deferred.map((f) => ({ claim: f.claim, lens: f.lens })),
      refute_duplicates_collapsed: duplicates.map((f) => ({ claim: f.claim, lens: f.lens })),
      unearned_questions: unearned.map((q) => ({ from: q.from, question: q.question })),
      coverage_gaps: verdictGaps,
      triage: gateStanding,
      triage_loe: triageLoe,
      dismissals_refuted: gateKilled.map((f) => ({ claim: f.claim, votes: f.votes })),
      dismissals_contested: gateContested.map((f) => ({ claim: f.claim, votes: f.votes })),
      dismissals_unattacked: gateDeferred.map((f) => ({ claim: f.claim, lens: f.lens })),
      gate_coverage: gateCoverage,
      critique_ran: !!critique,
    },
    usage,
  }
}
