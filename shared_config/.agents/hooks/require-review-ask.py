#!/usr/bin/env python3
# PreToolUse hook: before the next review-roles launch of an active review-and-fix
# run, require the Step 3 ask in STEP-3-AND-4.md to have happened.
#
# Two triggers. The last two iterations both logged any_logic_change=false. Or
# the last three each had self-inflicted findings over half of the kept ones.
# Either one denies the launch until the log holds a run-level user-decision or
# an ask-suppressed line after the triggering iteration's any_logic_change line.
# A user-decision on a file locus is a Step 2 answer and does not count.
#
# The ask was a reading instruction before this hook. The measured runs in
# ~/.melvin/config/AGENTS.md skipped it, and a deny cannot be skipped.
#
# The launch is matched per agent. Claude runs the saved review-roles Workflow.
# Codex runs `node .../run.mjs review-roles` through Bash. Gemini runs
# run_workflow on review_roles.py. Any failure prints nothing.

import os
import re
import sys

try:
    sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
    from hooklib.markers import marker_path
    from hooklib.model import Decision, Request
    from hooklib.run import main
except Exception:
    sys.exit(0)

CODEX_LAUNCH_RE = re.compile(r"\brun\.mjs\s+review-roles(?![\w-])")
REVIEW_ROLES_NAMES = ("review-roles", "review_roles")

ITER_RE = re.compile(r"\b(?:t0|stamps:|severity)\s+iter=(\d+)\b|^##+\s+Iteration\s+(\d+)\b")
LOGIC_RE = re.compile(r"\bany_logic_change=(true|false)\b", re.IGNORECASE)
ASK_SUPPRESSED_RE = re.compile(r"\bask-suppressed\s+iter=(\d+)\b")
USER_DECISION_RE = re.compile(r"\buser-decision\s+iter=(\d+)\b")
LOCUS_RE = re.compile(r"\blocus=(\S+)")
# Step 3 logs locus=loop for its last-pass answer, and this hook's own deny asks for locus=run.
RUN_LOCI = ("run", "loop")
SEVERITY_RE = re.compile(
    r"\bseverity\s+iter=(\d+)\s+kept:\s*critical=(\d+)\s+major=(\d+)\s+minor=(\d+)\s+suggestion=(\d+)"
)
SELF_INFLICTED_COUNT_RE = re.compile(r"\bself_inflicted(?:_count)?=(\d+)\b")
SELF_INFLICTED_ITEM_RE = re.compile(r"\bself-inflicted\s+iter=(\d+)\s+finding=(\S+)")

REASON = (
    "Step 3 ask trigger fired: {why}. Ask the user with the four facts in "
    "review-and-fix STEP-3-AND-4.md before launching iteration {next}, then append "
    "'user-decision iter={last} locus=run chose=<continue|stop>' to the run log, "
    "or 'ask-suppressed iter={last} ...' under --full."
)


def is_review_launch(req: Request) -> bool:
    """Report whether this tool call starts the review-roles batch."""
    if req.tool == "workflow":
        wf = req.workflow or {}
        name = wf.get("name")
        if isinstance(name, str) and name.strip() in REVIEW_ROLES_NAMES:
            return True
        path = wf.get("scriptPath")
        if isinstance(path, str) and path.strip():
            stem = os.path.splitext(os.path.basename(path.strip()))[0]
            return stem in REVIEW_ROLES_NAMES
        return False
    if req.tool == "shell":
        return bool(CODEX_LAUNCH_RE.search(req.command))
    return False


def is_run_level(line: str) -> bool:
    """Report whether a decision line answers the Step 3 ask rather than a Step 2 question."""
    if ASK_SUPPRESSED_RE.search(line):
        return True
    if not USER_DECISION_RE.search(line):
        return False
    m = LOCUS_RE.search(line)
    return m is None or m.group(1) in RUN_LOCI


def check_run_log(text: str):
    """Return a deny reason when a trigger fired with no answer after it, else None."""
    cur = None
    logic, logic_line, kept, si_count, si_items = {}, {}, {}, {}, {}
    decisions = []
    for idx, line in enumerate(text.splitlines()):
        m = ITER_RE.search(line)
        if m:
            cur = int(m.group(1) or m.group(2))
        if is_run_level(line):
            decisions.append(idx)
        m = SEVERITY_RE.search(line)
        if m:
            kept[int(m.group(1))] = sum(int(m.group(i)) for i in range(2, 6))
        m = SELF_INFLICTED_ITEM_RE.search(line)
        if m:
            si_items.setdefault(int(m.group(1)), set()).add(m.group(2))
        if cur is None:
            continue
        m = LOGIC_RE.search(line)
        if m:
            logic[cur] = m.group(1).lower() == "true"
            # The first line counts, so a summary repeating it cannot move past an answer.
            logic_line.setdefault(cur, idx)
        m = SELF_INFLICTED_COUNT_RE.search(line)
        if m:
            si_count[cur] = int(m.group(1))

    def answered(after: int) -> bool:
        return any(idx >= after for idx in decisions)

    done = sorted(logic)
    if len(done) >= 2:
        a, b = done[-2], done[-1]
        if a == b - 1 and not logic[a] and not logic[b] and not answered(logic_line[b]):
            why = f"iterations {a} and {b} both had any_logic_change=false"
            return REASON.format(why=why, next=b + 1, last=b)

    si = {it: len(items) for it, items in si_items.items()}
    si.update(si_count)
    its = sorted(set(si) & set(kept) & set(logic_line))
    if done and len(its) >= 3:
        a, b, c = its[-3:]
        if (
            c == done[-1]
            and b == a + 1
            and c == b + 1
            and all(kept[i] > 0 and si[i] * 2 > kept[i] for i in (a, b, c))
            and not answered(logic_line[c])
        ):
            why = f"iterations {a}, {b} and {c} each had self-inflicted findings over half of kept"
            return REASON.format(why=why, next=c + 1, last=c)
    return None


def decide(req: Request) -> Decision:
    if not req.session_id or not is_review_launch(req):
        return Decision("none")
    try:
        with open(marker_path(req.agent, req.session_id), encoding="utf-8") as fh:
            log_path = fh.read().strip()
        if not log_path:
            return Decision("none")
        with open(log_path, encoding="utf-8") as fh:
            text = fh.read()
    except OSError:
        return Decision("none")
    reason = check_run_log(text)
    return Decision("deny", reason) if reason else Decision("none")


if __name__ == "__main__":
    sys.exit(main(decide, sys.argv[1:]))
