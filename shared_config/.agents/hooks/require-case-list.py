#!/usr/bin/env python3
# PreToolUse hook (Bash): inside a review-and-fix run, deny a `git commit` whose
# staged diff changes code when the run log has no case list for the current
# iteration.
#
# review-and-fix's IMPLEMENTER.md section 0 says a logic group writes three
# `cases iter=<N> ...` lines before any edit, the last carrying `reaches=`, the
# finding's case and each neighbour the change touches. That list exists
# because the self-inflicted logic fixes on the logged runs were the neighbour
# the finding did not name. On the run that made the rule's case, the list was
# written in iteration 1 and skipped in iterations 2 to 4, and each of those
# iterations fixed a bug the previous one's fix had introduced in the same two
# files. A reading instruction decays with the iteration count. A deny does
# not.
#
# When the iteration's `reaches=` names paired state (release, lock, unlock,
# retry, transaction, rollback, acquire), an `invariant=` line is required as
# well, since the measured fix chains were one exit of such a region per
# iteration with the property never written down.
#
# Scope. The hook does nothing unless
#   ~/.melvin/config/logs/review-and-fix/.active-<session_id>
# exists, which review-and-fix writes at Step 0 and deletes at the Final
# Report, so a commit outside a run is untouched. The current iteration comes
# from the log's own markers, `t0 iter=N`, `## Iteration N` and `stamps: iter=N`,
# and a bare `t0=` after the last stamps line opens the next one, since the
# logs write any of those. Code means an added or removed
# line in a source file that is not blank and not a comment. A diff confined to
# prose files, test files, or comment lines needs no case list, since those
# groups write none. The check is per iteration and not per commit, so the
# pre-commit follow-up commit passes on the list the iteration already wrote.
# Three checks read more than code lines. Any commit, prose and test ones
# included, needs the iteration's findings scored first and a `t_fix` stamp
# taken from the clock, and a code commit on a second reopen of a locus needs
# the user's decision for that locus.
#
# The override is a CASE_LIST_OK=1 prefix, which passes here. Any failure is
# silent. A broken check must not block every commit.

import importlib.util
import os
import re
import shlex
import subprocess
import sys

try:
    sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
    from hooklib.markers import marker_path
    from hooklib.model import Decision, Request
    from hooklib.run import main
except Exception:
    # The import is outside main(), so it has its own guard. No library, no check.
    sys.exit(0)

KNOWN_GIT_PATHS = {"git", "/usr/bin/git", "/opt/homebrew/bin/git", "/usr/local/bin/git", "/opt/local/bin/git"}
VALUE_OPTS = {"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix"}
ASSIGN = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*=")

CODE_EXTS = {".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".py", ".go", ".rb", ".java", ".kt", ".kts",
             ".swift", ".rs", ".c", ".h", ".cc", ".cpp", ".hpp", ".cs", ".scala", ".php", ".dart", ".sql", ".sh"}
COMMENT_STARTS = ("//", "#", "/*", "*", "--")
# A test file is named as one. A helper or fixture under a test directory is
# logic, per review-and-fix's CLASSIFIER.md, so the directory alone is not enough.
TEST_PATH = re.compile(r"\.(test|spec)\.[a-z]+$|_test\.[a-z]+$|(^|/)test_[^/]+\.py$|(^|/)[^/]*\.(test|spec)\.[a-z]+\.snap$")


def _tokens(s):
    try:
        lex = shlex.shlex(s, posix=True, punctuation_chars=True)
        lex.whitespace_split = True
        return list(lex)
    except ValueError:
        return []


def _is_git_commit(cmd):
    for line in cmd.splitlines():
        tokens = _tokens(line)
        starts = [0] + [i + 1 for i, t in enumerate(tokens) if t in {";", "&&", "||", "|"}]
        for s in starts:
            while s < len(tokens) and ASSIGN.match(tokens[s]) and tokens[s] not in KNOWN_GIT_PATHS:
                s += 1
            if s >= len(tokens) or tokens[s] not in KNOWN_GIT_PATHS:
                continue
            i = s + 1
            while i < len(tokens) and tokens[i].startswith("-"):
                i += 2 if tokens[i] in VALUE_OPTS else 1
            if i < len(tokens) and tokens[i] == "commit":
                return True
    return False


def _staged_diff(cwd):
    try:
        out = subprocess.run(["git", "diff", "--cached", "-U0", "--no-color", "--no-ext-diff"],
                             cwd=cwd, capture_output=True, text=True, timeout=20)
    except Exception:
        return ""
    return out.stdout if out.returncode == 0 else ""


def _changes_code(diff):
    path = None
    prev = ""
    for raw in diff.splitlines():
        if raw.startswith("+++ ") and prev.startswith("--- "):
            p = raw[4:].strip()
            if p == "/dev/null":
                # A deleted file. Its removed lines are code too, so the path
                # comes from the `--- a/` side.
                q = prev[4:].strip()
                path = None if q == "/dev/null" else re.sub(r"^a/", "", q)
            else:
                path = re.sub(r"^b/", "", p)
            prev = raw
            continue
        prev = raw
        if raw.startswith(("--- ", "diff ", "index ", "@@")):
            continue
        if path is None or not (raw.startswith("+") or raw.startswith("-")):
            continue
        if os.path.splitext(path)[1].lower() not in CODE_EXTS or TEST_PATH.search(path):
            continue
        body = raw[1:].strip()
        if not body or body.startswith(COMMENT_STARTS):
            continue
        return path
    return None


def _current_iter(log_text):
    # The logs mark an iteration three ways, and a run may use any of them:
    # `t0 iter=N ...` at the start, `## Iteration N` as a heading, and
    # `stamps: iter=N ...` at the end. Some write a bare `t0=<time>` with no
    # iteration number, so a bare t0 after the last stamps line means the next
    # iteration has started. Fail open when none of these is present.
    started = [int(m) for m in re.findall(r"^t0 iter=(\d+)", log_text, re.M)]
    started += [int(m) for m in re.findall(r"^#+ Iteration (\d+)\s*$", log_text, re.M)]
    completed = [int(m) for m in re.findall(r"^stamps: iter=(\d+)", log_text, re.M)]
    cur = max(started + completed) if (started or completed) else None
    last_stamp = max((m.end() for m in re.finditer(r"^stamps: iter=\d+", log_text, re.M)), default=-1)
    bare_t0_after = any(m.start() > last_stamp for m in re.finditer(r"^t0=\S", log_text, re.M))
    if completed and bare_t0_after and (not started or max(started) <= max(completed)):
        cur = max(completed) + 1
    return cur


def _unasked_reopens(log_text, it):
    # A locus this iteration reopened that an earlier reopened line already
    # named is a second reopen, which the skill sends to the user. Loci are
    # matched as written, with whitespace collapsed, because the orchestrator
    # copies the earlier line's locus when it logs the next one.
    def locs(line):
        # Every locus= on the line, since one line can batch several.
        return [re.sub(r"\s+", " ", v.strip('"')) for v in re.findall(r"\blocus=(\"[^\"]*\"|\S+)", line)]
    lines = re.findall(r"^reopened iter=(\d+)\b(.*)$", log_text, re.M)
    # A held-finding answer (AGGREGATING.md step 5) is keep or drop for one
    # finding. It is not the user deciding a reopened locus.
    decided = {
        l
        for r in re.findall(rf"^user-decision iter={it}\b(.*)$", log_text, re.M)
        if not re.search(r"\bchose=held-(keep|drop)\b", r)
        for l in locs(r)
    }
    out = []
    for n, rest in lines:
        if int(n) != it:
            continue
        for l in locs(rest):
            if l in out or l in decided:
                continue
            if any(l in locs(r) and int(m) < it for m, r in lines):
                out.append(l)
    return out


SCORED_BY = r"(?:scorer|scorer-retry|review-scorer|inline-fallback|mixed)"


def _scored(log_text, it):
    # The scorer's own usage line proves it ran, since the skill launches it
    # before any fallback. A `scored` line counts only with a by= value the
    # skill defines, so "kept by reviewer agreement" is not a score.
    return bool(
        re.search(rf"^usage kind=review-scorer\b.*\btag=[A-Za-z0-9]*iter{it}\b", log_text, re.M)
        or re.search(rf"^scored iter={it}\b.*\bby={SCORED_BY}\b", log_text, re.M)
    )


HOOK_DIR = os.path.dirname(os.path.realpath(__file__))
ISO_SECOND = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d")


def _t_fix_problem(log_text, it, transcript):
    # The stamp is checked here and not only at the run's end, because at a
    # fix commit the run can still take it from the clock. At the end the real
    # time is gone and the only way out is an override.
    lines = [ln for ln in re.findall(r"^t_fix\b.*$", log_text, re.M) if re.search(rf"\biter={it}\b", ln)]
    if not lines:
        # Some runs write a bare `t_fix=<time>`. One after the previous
        # iteration's stamps line belongs to this iteration.
        prev = [m.end() for m in re.finditer(rf"^stamps: iter={it - 1}\b", log_text, re.M)]
        tail = log_text[prev[-1]:] if prev else log_text
        lines = [ln for ln in re.findall(r"^t_fix\b.*$", tail, re.M) if "iter=" not in ln]
    times = [t for ln in lines for t in ISO_SECOND.findall(ln)]
    if not times:
        return "missing"
    if not transcript:
        return None
    spec = importlib.util.spec_from_file_location("rlc", os.path.join(HOOK_DIR, "require-run-log-complete.py"))
    rlc = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(rlc)
    typed = rlc._typed_times(transcript)
    return times[-1] if times[-1] in typed else None


def decide(req: Request) -> Decision:
    cmd = req.command
    if not _is_git_commit(cmd):
        return Decision("none")
    if any(t.startswith("CASE_LIST_OK=") for t in _tokens(cmd)):
        return Decision("none")
    marker = marker_path(req.agent, req.session_id)
    try:
        with open(marker) as fh:
            run_log = fh.read().strip()
        with open(run_log) as fh:
            log_text = fh.read()
    except OSError:
        return Decision("none")
    it = _current_iter(log_text)
    if it is None:
        return Decision("none")
    # The value is the quoted text alone, so a later field on the same line
    # cannot leak into it. An unquoted value runs to the next whitespace.
    problem = None
    reaches = re.findall(rf"^cases iter={it} .*?(?:^|\s)reaches=(?:\"([^\"]*)\"|(\S+))", log_text, re.M)
    reaches = [a or b for a, b in reaches]
    if reaches:
        # Paired state needs its property written down beside the exits. The
        # words are the ones the measured chains were about. A bare "claim" is
        # ordinary prose too often, so it counts as paired only beside a release.
        def paired(r):
            if re.search(r"\b(release|unlock|rollback|acquire|transaction|retr(?:y|ies|ied|ying)|lock)(s|ed|ing|es)?\b", r, re.I):
                return True
            return False
        # The field has to sit outside any quoted value, or "invariant=" quoted
        # inside reaches text would pass for the line.
        has_invariant = any(
            re.search(r"(^|\s)invariant=", re.sub(r"\"[^\"]*\"", '""', ln))
            for ln in re.findall(rf"^cases iter={it} .*$", log_text, re.M)
        )
        if any(paired(r) for r in reaches) and not has_invariant:
            problem = "invariant"
    else:
        problem = "cases"
    unasked = _unasked_reopens(log_text, it)
    cwd = req.cwd or os.getcwd()
    git_ok = req.has("git_cwd")
    diff = _staged_diff(cwd) if git_ok else ""
    # With no git to run, whether the commit changes anything is unknown, so it counts as a fix.
    has_diff = bool(diff.strip()) or not git_ok
    # Every fix commit needs this iteration's findings scored, prose and
    # test commits included, since unscored findings reach those too. Inside
    # a run only Step 2 commits, so a commit here is a fix unless the user
    # asked for it, and the reason below says how to pass that one.
    unscored = not _scored(log_text, it) and has_diff
    try:
        stamp = _t_fix_problem(log_text, it, req.transcript_path if req.has("transcript") else None) if has_diff else None
    except Exception:
        stamp = None
    if not problem and not unasked and not unscored and not stamp:
        return Decision("none")
    path = _changes_code(diff) if git_ok else None
    if not path:
        problem, unasked = None, []
        if not unscored and not stamp:
            return Decision("none")
    parts = []
    if stamp == "missing":
        parts.append(
            f"The run log has no `t_fix iter={it} <time>` line. SKILL.md Step 2: before the first fix, run "
            f"a bare `date -u +%FT%TZ`, then append `t_fix iter={it} <its output>` on its own line.")
    elif stamp:
        parts.append(
            f"`t_fix iter={it}` reads {stamp}, a time this session wrote before any tool printed it. Run a "
            f"bare `date -u +%FT%TZ` now and replace the line with `t_fix iter={it} <its output>`. The fix "
            "phase started earlier than that, which the iteration summary can say.")
    if unscored:
        parts.append(
            f"Iteration {it}'s findings have no score: the run log has neither the scorer's "
            f"`usage kind=review-scorer ... tag=iter{it}` line nor a `scored iter={it} by=<scorer|scorer-retry|"
            "inline-fallback|mixed> ...` line. AGGREGATING.md step 4: launch review-scorer on the merged "
            "findings, drop everything under 50, log the scored line, then fix. Reviewer agreement is not "
            "a score, and inline-fallback is for a scorer that was launched and failed. If this commit is "
            "not a fix for this iteration's findings, such as one the user asked for, say so and prefix it "
            "with CASE_LIST_OK=1.")
    if problem == "invariant":
        parts.append(
            f"This commit changes code ({path}) and iteration {it}'s case list mentions paired state "
            f"(claim, release, lock, retry, transaction) with no `cases iter={it} ... invariant=\"...\"` line. "
            "State what must hold on every exit of the region, and list each exit in reaches=, per "
            "IMPLEMENTER.md section 0.")
    elif problem == "cases":
        parts.append(
            f"This commit changes code ({path}) and the run log has no case list for iteration {it}. "
            f"IMPLEMENTER.md section 0: before a logic edit, append `cases iter={it} findings=<ids> changes=\"...\"`, "
            f"`... keeps=\"...\"` and `... reaches=\"<the finding's case>; <each neighbour>\"` to the run log, "
            "pin each working neighbour with an assertion, then commit. A prose- or test-only diff does not "
            "need one.")
    if unasked:
        parts.append(
            "Iteration {it} reopened {locs}, each already reopened earlier in this run, and the log has no "
            "`user-decision iter={it} locus=<same locus> chose=...` line for it. SKILL.md Step 2 sub-step 2: the "
            "second reopen of a locus goes to the user, not to the tree. Put the decisions, the fact each "
            "claimed and the finding in front of the user with AskUserQuestion, log their answer, then commit."
            .format(it=it, locs=", ".join(f"`{l}`" for l in unasked)))
    parts.append(
        "CASE_LIST_OK=1 in front of the command overrides, and puts the commit in front of the user. "
        f"If no review-and-fix run is in progress in this session, the marker {marker} is stale from an "
        "earlier run that did not reach its Final Report. Delete it and commit again.")
    if not req.has("transcript"):
        parts.append(f"Not checked on {req.agent}: typed t_fix stamp.")
    if not git_ok:
        parts.append(f"Not checked on {req.agent}: staged code diff.")
    return Decision("deny", " ".join(parts))


if __name__ == "__main__":
    sys.exit(main(decide, sys.argv[1:]))
