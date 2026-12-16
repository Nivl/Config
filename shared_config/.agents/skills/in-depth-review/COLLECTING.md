# Collecting scorer results

Used by Step 2 to collect the batched scoring agents. Wherever this file says "agent," read it as a
launched scorer. Wherever it says "missing bookkeeping," read it as marking every finding in that
scorer's batch that came back without a score `unscored: true` with `confidence: null`.

The reviewer roles are not collected this way any more. They run inside the `review-roles`
workflow, whose runner is a barrier in code that resolves every role to output or `null`
before the call returns, and nothing in this file applies to them. Scorers are still delegated
from this skill's own context, and the rules below are how their results arrive.

How a delegated agent's result reaches you differs per agent. The mechanism, and the collection
protocol that goes with it, is in the "Collecting scorer results" section of
`references/<your agent>.md`. Read it before you launch the scorers. The rules on this page hold
for every agent.

**An agent's output reaches the parent through the text it returns, and nowhere else.** Every
agent prompt must instruct it to put its COMPLETE output in its FINAL TEXT OUTPUT.

**Agents send nothing anywhere.** Never instruct an agent to use a message tool, agent teams, or a
shared file. An agent has no resolvable address for you. An agent TYPE is not an agent id, so an
attempt fails every time. One measured run burned 256 such attempts and delivered nothing. The
output goes in the returned text, and that is the only channel.

**Never stop collecting while a launched scorer is unaccounted for**, unless you are declaring it
in the missing bookkeeping at that point. Follow your references page for how long to wait and
when to give up. Do not treat a give-up as clean.

A result that arrives AFTER the give-up point is still that agent's report. Fold it into the pool
and clear it from the missing bookkeeping. The accounting is final only at the moment the caller
emits its own final output, not at the moment the give-up fires.

**Your final output is the report, never a status update.** If agents are still unaccounted for
when you give up, emit the report with them marked missing. Never return a progress note
saying you are still waiting.

**An agent that never reports has reported nothing**, whatever it may have produced elsewhere.
Classify it as missing per the caller's bookkeeping. Do not hunt for its output in another channel
and splice it in. That makes delivery depend on luck rather than on the contract.

This section is written this way because the shorter version failed in practice. A parent told
only to read a result that the launch never produced had nothing to read, stopped, and then
invented findings for three agents it never heard from.
