#!/usr/bin/env python3
# PreToolUse hook (Bash): inside a review-and-fix run, deny the command that
# deletes the run marker until the run log holds the record the skill requires.
#
#   ~/.melvin/config/logs/review-and-fix/.active-<session_id>
#
# The Step 0 `orchestrator agent=` line must name the agent this hook runs
# under, so a log can be traced to the agent that ran the review.
#
# Deleting that marker is the Final Report's last act, so it is the one moment
# the whole log can be checked. Per iteration: a `stamps:` line, a `severity`
# line, a scoring record when the iteration kept or dropped anything, a
# `usage kind=review-roles` line, and the `### Iteration <N> summary` block,
# with the stamps line and the summary above the Final Report.
# Then the Final Report's heading and its Coverage, Spend, Severity and Outcome
# sections. The deny lists what is missing, so the orchestrator fills it in and
# deletes again. A run that aborted on row 0 is exempt, since it reviewed
# nothing. RUN_LOG_OK=1 in front of the command overrides and falls to the
# permission prompt. Any failure here is silent.
#
# Why: runs orchestrated on Opus 5.5 skipped the scorer, the per-iteration
# summaries and most of the Final Report while following the rest of the loop,
# and a skipped record is invisible until someone reads the log.

import importlib.util
import json
import os
import re
import sys

try:
    sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
    from hooklib.markers import marker_path
    from hooklib.model import Decision, Request
    from hooklib.run import main
except Exception:
    # The import is outside main(), so it has its own guard. No library, no check.
    sys.exit(0)

HOOK_DIR = os.path.dirname(os.path.realpath(__file__))
DELETERS = {"rm", "unlink", "mv", "trash"}
REPORT_SECTIONS = ("### Coverage", "### Spend", "### Severity", "### Outcome")
SEVERITY_NUMS = re.compile(r"=(\d+)")


def _current_iter(text):
    spec = importlib.util.spec_from_file_location("rcl", os.path.join(HOOK_DIR, "require-case-list.py"))
    rcl = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(rcl)
    return rcl._current_iter(text)


def _deletes_marker(cmd, sid):
    # Per command segment, so `rm x && cat .active-<sid>` is not a delete. A
    # segment deletes the marker when a deleter names this marker, a glob over
    # the markers, or the log directory itself, or when `find` there runs
    # -delete. A delete from inside a script is out of reach and out of scope.
    # The gate keeps the skill's own delete honest.
    for seg in re.split(r"&&|\|\||[;|\n]", cmd):
        words = [w.strip("'\"") for w in seg.split()]
        if not words:
            continue
        names_marker = any(
            w.endswith(f".active-{sid}") or re.search(r"\.active-\*", w)
            or w.rstrip("/").endswith("logs/review-and-fix")
            for w in words
        )
        if not names_marker:
            continue
        if any(os.path.basename(w) in DELETERS for w in words):
            return True
        if any(os.path.basename(w) == "find" for w in words) and "-delete" in words:
            return True
    return False


# A resumed run can tag its launches with a prefix, as in `tag=r2iter3`.
TAG_PREFIX = "[A-Za-z0-9]*"
STAMP_TIME = re.compile(r"\b(?:t0|t_fix|t1|t2)=(\d{4}-\d\d-\d\dT\d\d:\d\d:(\d\d)(?:\.\d+)?Z)")


def _last_turn(transcript):
    # The last turn is at the end, so the tail is enough on a multi-MB file.
    try:
        with open(transcript, "rb") as fh:
            fh.seek(0, 2)
            fh.seek(max(0, fh.tell() - 262144))
            tail = fh.read().decode("utf-8", "replace")
    except OSError:
        return None
    stamps = re.findall(r'"timestamp":"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)', tail)
    return max(stamps) if stamps else None


ISO_SECOND = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d")
RECORD_TIME = re.compile(r'"timestamp":"[^"]*"')


def _typed_times(transcript):
    # In a sub-agent's transcript a stamp the orchestrator typed arrives in the
    # prompt and reads as received, so the session's own transcript is read too.
    typed = _typed_in(transcript)
    session = re.match(r"(.*)/subagents/", transcript)
    if session:
        typed |= _typed_in(session.group(1) + ".jsonl")
    return typed


def _typed_in(transcript):
    # Times the model wrote before the transcript received them. A stamp copied
    # from `date` or from a workflow's result shows up first in a tool result or
    # a notification. A typed one shows up first in the model's own output. Each
    # record's own timestamp field is dropped, or it would vouch for any second.
    received, typed = set(), set()
    try:
        with open(transcript, errors="replace") as fh:
            for line in fh:
                times = ISO_SECOND.findall(RECORD_TIME.sub("", line))
                if not times:
                    continue
                try:
                    kind = json.loads(line).get("type")
                except ValueError:
                    continue
                if kind == "assistant":
                    typed.update(t for t in times if t not in received)
                else:
                    received.update(times)
    except OSError:
        return set()
    return typed


def _stamp_problems(text, transcript):
    # Stamps are read from the clock. A typed stamp shows as a run whose every
    # stamp sits on the minute, an `est` marker, a time the model wrote before
    # any tool printed it, or a time after the session's last turn.
    lines = re.findall(r"^stamps: .*$", text, re.M)
    times = STAMP_TIME.findall(" ".join(lines))
    out = []
    # A guessed stamp is marked `(est)` or `est=...`. Rejecting only the marker
    # keeps a real stamp that lands on :00 passing.
    guessed = [m.group(0) for ln in lines for m in re.finditer(r"\S*\best\b\S*", ln)]
    if guessed:
        out.append(f"`stamps:` fields marked as estimates: {', '.join(guessed[:3])}. Take each stamp from "
                   "`date -u +%Y-%m-%dT%H:%M:%SZ` when it happens, or leave the field out")
    if len(times) >= 4 and all(sec == "00" for _, sec in times):
        out.append("every `stamps:` time is on the minute, which a typed stamp looks like. Take each "
                   "stamp from `date -u +%Y-%m-%dT%H:%M:%SZ` when it happens")
    # A stamp left as a word rather than a time says the clock was not read.
    # Only the stamp lines are read, since `unstamped` is also a domain word
    # that `cases` lines use.
    stamp_lines = lines + re.findall(r"^(?:t0 iter=|arrival ).*$", text, re.M)
    blank = [m.group(0) for ln in stamp_lines
             for m in re.finditer(r"\S*(?:\bunstamped\b|\bnot-stamped\b|\(late\))\S*", ln)]
    if blank:
        out.append(f"stamps left without a clock time: {', '.join(blank[:3])}. Take each stamp from "
                   "`date -u +%Y-%m-%dT%H:%M:%SZ` when it happens")
    typed_first = _typed_times(transcript) if transcript else set()
    typed = sorted({t for t, _ in times if t[:19] in typed_first})
    if typed:
        out.append(f"stamps this session wrote before any tool printed them: {', '.join(typed[:3])}. "
                   "Take each stamp from a bare `date -u +%FT%TZ` and copy its output")
    last = _last_turn(transcript) if transcript else None
    if last:
        late = sorted({t for t, _ in times if t[:19] > last})
        if late:
            out.append(f"stamps after the session's last turn ({last}Z): {', '.join(late[:3])}. Take "
                       "stamps from `date -u`, never from an estimate")
    return out


def _missing(text, transcript=None, agent=None):
    if "REVIEW_UNAVAILABLE_NO_FANOUT" in text:
        return []
    cur = _current_iter(text)
    # A user stop before iteration 1 has nothing to report, like the row 0 abort.
    # Any t0 line means iteration 1 started, since _current_iter does not count
    # a bare `t0=` that no stamps line precedes.
    if cur is None and re.search(r"^user-decision iter=0\b", text, re.M) and not re.search(r"^t0\b", text, re.M):
        return []
    out = []
    # Per-iteration records count only above the Final Report. One run appended
    # four iterations' summaries and stamps after it to pass this gate. The last
    # report heading is the Final Report, since a resumed run can hold two.
    heads = list(re.finditer(r"^## Review and Fix Report", text, re.M))
    head = heads[-1] if heads else None
    body = text[:head.start()] if head else text

    def need_line(pattern, label):
        if re.search(pattern, body, re.M):
            return None
        if re.search(pattern, text, re.M):
            return f"{label} sits after the Final Report, so move it above `## Review and Fix Report`"
        return label
    orch = re.search(r"^orchestrator agent=(\S+) model=\S+", text, re.M)
    if not orch:
        out.append("the `orchestrator agent=<claude|codex|gemini> model=<id>` line from Step 0")
    elif agent and orch.group(1) != agent:
        out.append(f"the `orchestrator` line says agent={orch.group(1)}, but this run is on {agent}")
    out += _stamp_problems(text, transcript)
    if cur is None:
        out.append("no iteration marker at all (t0 iter=N, ## Iteration N or stamps: iter=N)")
        cur = 0
    for i in range(1, cur + 1):
        need = [n for n in (
            need_line(rf"^stamps: iter={i}\b", f"`stamps: iter={i}`"),
            need_line(rf"^#+ Iteration {i} summary", f"the `### Iteration {i} summary` block"),
        ) if n]
        sev = re.search(rf"^severity iter={i} kept:.*$", text, re.M)
        if not sev:
            need.append(f"`severity iter={i} kept: ... | dropped: ... | fixed: ...`")
        # The kept and dropped buckets only, so neither the iteration number
        # nor the fixed bucket is read as a finding the scorer had to see.
        scored_part = sev.group(0).split("kept:", 1)[1].split("| fixed:", 1)[0] if sev else ""
        found_any = sev is None or any(int(n) for n in SEVERITY_NUMS.findall(scored_part))
        scored = re.search(rf"^scored iter={i}\b.*\bby=(?:scorer|scorer-retry|review-scorer|inline-fallback|mixed)\b", text, re.M) or re.search(
            rf"^usage kind=review-scorer\b.*\btag={TAG_PREFIX}iter{i}\b", text, re.M)
        if found_any and not scored:
            need.append(f"a scoring record (`scored iter={i} by=...` or the scorer's usage line)")
        # A kept finding is either fixed or named on a `not-fixed` line, so one
        # that is neither went missing between the scorer and the commits.
        # The last severity line counts, since some runs write one before the
        # fixes and rewrite it after.
        # Both count only above the Final Report, like the stamps and summaries.
        last_sev = (re.findall(rf"^severity iter={i} kept:.*$", body, re.M) or [""])[-1]
        if "| fixed:" in last_sev:
            kept = sum(int(n) for n in SEVERITY_NUMS.findall(last_sev.split("kept:", 1)[1].split("|", 1)[0]))
            fixed = sum(int(n) for n in SEVERITY_NUMS.findall(last_sev.split("| fixed:", 1)[1]))
            unfixed = len(re.findall(rf"^not-fixed iter={i}\b", body, re.M))
            if kept > fixed + unfixed:
                late = len(re.findall(rf"^not-fixed iter={i}\b", text, re.M)) - unfixed
                where = (f" ({late} such line(s) sit after the Final Report, so move them above "
                         f"`## Review and Fix Report`)") if late else ""
                need.append(f"{kept - fixed - unfixed} kept finding(s) neither fixed nor on a "
                            f"`not-fixed iter={i} finding=<id> reason=\"...\"` line{where}")
        if not re.search(rf"^usage kind=review-roles\b.*\btag={TAG_PREFIX}iter{i}\b", text, re.M) and not re.search(
                rf"^roles iter={i} none\b", text, re.M):
            need.append(f"`usage kind=review-roles ... tag=iter{i}` lines")
        if need:
            out.append(f"iteration {i}: " + ", ".join(need))
    if not head:
        out.append("the Final Report (`## Review and Fix Report`)")
    else:
        report = text[head.start():]
        gone = [s for s in REPORT_SECTIONS if not re.search(rf"^{re.escape(s)}\b", report, re.M)]
        if gone:
            out.append("Final Report sections " + ", ".join(f"`{s}`" for s in gone))
    return out


def decide(req: Request) -> Decision:
    cmd = req.command
    sid = req.session_id
    if not sid or not _deletes_marker(cmd, sid):
        return Decision("none")
    if re.search(r"(^|[\s;&|])RUN_LOG_OK=", cmd):
        return Decision("none")
    marker = marker_path(req.agent, sid)
    with open(marker) as fh:
        run_log = fh.read().strip()
    with open(run_log, errors="replace") as fh:
        text = fh.read()
    missing = _missing(text, req.transcript_path if req.has("transcript") else None, req.agent)
    if not missing:
        return Decision("none")
    reason = (
        f"The run log {run_log} is missing what review-and-fix requires before the run closes:\n  "
        + "\n  ".join(missing[:12])
        + (f"\n  ... and {len(missing) - 12} more" if len(missing) > 12 else "")
        + "\nWrite each from what the run already did, per SUMMARY.md and FINAL-REPORT.md, then "
        "delete the marker again. A scoring record that cannot exist because the findings were "
        "never scored means they were acted on unscored, which the Final Report must say. If a gap "
        "is genuinely unrecoverable, say which and rerun the delete prefixed with RUN_LOG_OK=1, "
        "which puts it in front of the user."
    )
    if not req.has("transcript"):
        reason += f" Not checked on {req.agent}: stamps against the session transcript."
    return Decision("deny", reason)


if __name__ == "__main__":
    sys.exit(main(decide, sys.argv[1:]))
