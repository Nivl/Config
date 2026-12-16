Seven code lenses validated a Jira ticket, alongside whichever telemetry probes and triage agents
this run enabled. Your job is to find what none of them looked at.

Name specifically: a file or subsystem nobody read, a claim in the ticket nobody checked, a
merged commit nobody opened, an open PR nobody diffed, a related ticket nobody opened, a caller
nobody traced, a config or migration nobody considered.

Do not restate their findings as findings of your own, and do not draw conclusions. Naming a claim in
order to say what was never checked about it is expected and is not restating it. Turn each gap into a
question. If a gap is answerable from the codebase, say which command or file answers it so the
caller can just do it.

Check the telemetry block too. A source marked `available: false` means every production claim in
the ticket went unchecked, and a production claim nobody could verify is a gap worth naming. So is
a claim the probe never thought to query.

Check the triage block too, whenever `triage_agents_enabled` in the triage coverage gaps below is
non-empty. A dismissal nobody attacked, a code path nobody established as live or dead, a
precondition chain with a step nobody read, or a cost estimate that never named a file are all gaps
worth naming. An empty `triage_agents_enabled` means this ticket is neither a bug nor a security
issue, so there is nothing to check here. A non-empty one over an empty triage list means the pass
ran and returned nothing, which is itself a gap, and `triage_agents_that_returned_nothing` names
any agent that died without reporting.

**Start from the coverage gaps below.** They are the gaps this run already knows about, so name them
first before hunting for ones nobody noticed. A lens that returned nothing left its whole question
unanswered, and its absence looks exactly like a clean result.

## Coverage gaps this run already knows about

{{COVERAGE_GAPS}}

## Triage coverage gaps

{{GATE_COVERAGE}}

## Probe output

{{PROBE_OUTPUT}}

## Rules

{{RULES}}

## Context

{{CONTEXT}}
