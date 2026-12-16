"""The work-on-validate batch for Antigravity's run_workflow tool.

Investigate, Refute, Critique and Synthesize, as shared_config/.agents/workflows/CONTRACT.md
states them. Every prompt, brief, rules block, schema, cap and priority comes from
shared_config/.agents/workflows/work-on-validate/, and nothing here restates them. The reducers
below are ports of the pure functions in Claude's engine, branch for branch.
tests/gemini_workflows_test.sh runs the tallyVotes cases through both and requires the same lines.

What differs from Claude's engine, per the Gemini references page:
- Each stage runs on the Gemini tier in STAGE_MODELS. Every leaf runs as type "self".
- Each leaf has a time limit, args.agent_timeout_s (900 by default). A timeout is a dead agent.
- A refute pass with nothing to attack starts no skeptics. CONTRACT.md allows it.

MELVIN_WORKFLOW_FAKE_LEAF is the test seam, honored only with MELVIN_WORKFLOW_TEST=1 also set. When it names an executable, each leaf runs it with
the label, leaf type and model as arguments and the prompt on stdin, and parses what it prints.
Real and faked results both go through the same schema check.
"""

import asyncio
import json
import math
import os
import re
from pathlib import Path

STAGE_MODELS = {
    "lens": "pro",
    "telemetry": "flash",
    "triage": "pro",
    "skeptic": "pro",
    "critic": "pro",
    "synthesize": "pro",
}
DEFAULT_AGENT_TIMEOUT_S = 900.0
LEAF_TYPE = "self"


def _config_root():
    """Return shared_config, found from this file's real path or else under ~/.melvin/config.

    Resolving the path follows a symlinked install back into the repo. The runtime may not set
    __file__, and a copied install has no data beside it, so both fall back to the checkout.
    """
    here = globals().get("__file__")
    if here:
        root = Path(here).resolve().parents[2]
        if (root / ".agents" / "workflows").is_dir():
            return root
    return Path.home() / ".melvin" / "config" / "shared_config"


DATA_DIR = _config_root() / ".agents" / "workflows" / "work-on-validate"


def _read_template(rel):
    """Return a template file's text minus its one trailing newline."""
    text = (DATA_DIR / rel).read_text(encoding="utf-8")
    return text[:-1] if text.endswith("\n") else text


def _read_json(rel):
    """Return a JSON data file's parsed content."""
    return json.loads((DATA_DIR / rel).read_text(encoding="utf-8"))


def _fill(template, values):
    """Replace every {{NAME}} in one pass. A placeholder with no value raises KeyError."""
    return re.sub(r"\{\{([A-Z_]+)\}\}", lambda m: values[m.group(1)], template)


def _J(value):
    """Serialize the way JSON.stringify(value, null, 2) does."""
    return json.dumps(value, indent=2, ensure_ascii=False)


def _js_field(obj, key):
    """Print obj[key] the way a JavaScript template literal does. A missing key prints undefined."""
    if key not in obj:
        return "undefined"
    value = obj[key]
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (dict, list)):
        return "[object Object]" if isinstance(value, dict) else ",".join(str(v) for v in value)
    return str(value)


def _pick(obj, *keys):
    """Copy the given keys that obj has, as a JavaScript object literal drops undefined ones."""
    return {k: obj[k] for k in keys if k in obj}


def _is_integral(value):
    """Return whether a JSON value is a whole number, as JavaScript's Number.isInteger() is."""
    if isinstance(value, bool):
        return False
    if isinstance(value, int):
        return True
    return isinstance(value, float) and math.isfinite(value) and value.is_integer()


def _timeout_arg(name, default):
    """Return args[name] as seconds, or the default with a log line when it is not a number."""
    raw = args.get(name)
    if raw is None:
        return default
    try:
        value = float(raw)
    except (TypeError, ValueError):
        value = math.nan
    if isinstance(raw, bool) or not math.isfinite(value):
        log(f"{name}={json.dumps(raw)} is not a number, using the default {default:.0f}s")
        return default
    return value


_JSON_TYPES = {
    "string": lambda v: isinstance(v, str),
    # JSON has one number type, so 90.0 is an integer to JavaScript and must be one here too.
    "integer": lambda v: _is_integral(v),
    "number": lambda v: isinstance(v, (int, float)) and not isinstance(v, bool),
    "boolean": lambda v: isinstance(v, bool),
    "object": lambda v: isinstance(v, dict),
    "array": lambda v: isinstance(v, list),
    "null": lambda v: v is None,
}


def _conforms(value, schema):
    """Check value against the JSON Schema subset the data files use.

    _leaf runs this on every result, real or faked. The reads of agent payloads after _leaf rely on
    the schemas' required keys, so a payload that fails here must read as a dead agent.
    """
    types = schema.get("type")
    if types is not None:
        types = types if isinstance(types, list) else [types]
        if not any(_JSON_TYPES[t](value) for t in types):
            return False
    if "enum" in schema and value not in schema["enum"]:
        return False
    if isinstance(value, dict):
        if any(k not in value for k in schema.get("required", [])):
            return False
        for key, sub in schema.get("properties", {}).items():
            if key in value and not _conforms(value[key], sub):
                return False
    if isinstance(value, list) and "items" in schema:
        if not all(_conforms(v, schema["items"]) for v in value):
            return False
    if _JSON_TYPES["number"](value):
        if "minimum" in schema and value < schema["minimum"]:
            return False
        if "maximum" in schema and value > schema["maximum"]:
            return False
    return True


async def _fake_leaf(command, prompt, label, model):
    """Run the test leaf and return its parsed output, or None."""
    proc = await asyncio.create_subprocess_exec(
        command,
        label,
        LEAF_TYPE,
        model,
        stdin=asyncio.subprocess.PIPE,
        stdout=asyncio.subprocess.PIPE,
    )
    try:
        stdout, _ = await proc.communicate(prompt.encode("utf-8"))
    except asyncio.CancelledError:
        # A timeout cancels the wait. Kill the leaf so it does not outlive the run.
        proc.kill()
        raise
    if proc.returncode != 0 or not stdout.strip():
        return None
    try:
        return json.loads(stdout)
    except ValueError:
        return None


FAKE_LEAF = os.environ.get("MELVIN_WORKFLOW_FAKE_LEAF")
if FAKE_LEAF and os.environ.get("MELVIN_WORKFLOW_TEST") != "1":
    log("MELVIN_WORKFLOW_FAKE_LEAF is set without MELVIN_WORKFLOW_TEST=1, ignoring it")
    FAKE_LEAF = None
if FAKE_LEAF:
    log("MELVIN_WORKFLOW_FAKE_LEAF is set, leaves are faked")
AGENT_TIMEOUT_S = _timeout_arg("agent_timeout_s", DEFAULT_AGENT_TIMEOUT_S)


async def _leaf(prompt, schema, label, stage):
    """Run one leaf and return its result, or None when it died, timed out or broke its schema."""
    model = STAGE_MODELS[stage]

    async def call():
        """Start the leaf through the seam or through the runtime's agent()."""
        if FAKE_LEAF:
            return await _fake_leaf(FAKE_LEAF, prompt, label, model)
        return await agent(prompt, schema=schema, role=label, type_name=LEAF_TYPE, model=model)

    try:
        out = await asyncio.wait_for(call(), timeout=AGENT_TIMEOUT_S) if AGENT_TIMEOUT_S > 0 else await call()
        if out is not None and not _conforms(out, schema):
            log(f"{label} returned output that fails its schema")
            return None
        return out
    except asyncio.TimeoutError:
        log(f"{label} timed out after {AGENT_TIMEOUT_S:.0f}s")
        return None
    except Exception as exc:  # noqa: BLE001
        # A leaf that ends without calling finish raises here. CONTRACT.md makes a dead agent
        # null, and letting it propagate would cancel every other agent in the barrier.
        log(f"{label} failed: {exc}")
        return None


# ---------------------------------------------------------------------------------------------
# Pure reducers, ported from Claude's engine. JavaScript compares these findings by object
# identity in Sets, so the ports compare id() and never copy a finding they must find again.


def round_robin(queues):
    """Interleave the queues, taking index 0 from each before any queue's index 1."""
    total = sum(len(q) for q in queues)
    ordered = []
    rnd = 0
    while len(ordered) < total:
        moved = False
        for q in queues:
            if len(q) > rnd:
                ordered.append(q[rnd])
                moved = True
        if not moved:
            break
        rnd += 1
    return ordered


def _norm(value):
    """Trim and lowercase a key part, treating a missing value as the empty string."""
    return (value or "").strip().lower()


def select_for_refutation(critical, cap, priority):
    """Collapse duplicate critical findings, flag contradictions, and pick up to cap by priority."""
    seen = {}
    duplicates = []
    for f in critical:
        key = "::".join([_norm(f.get("claim")), _norm(f.get("locator")), _norm(f.get("status"))])
        if key in seen:
            duplicates.append(f)
            kept = seen[key]
            kept["also_reported_by"] = [*kept.get("also_reported_by", []), f.get("lens")]
            continue
        seen[key] = f

    by_claim = {}
    for f in seen.values():
        ck = f"{_norm(f.get('claim'))}::{_norm(f.get('locator'))}"
        by_claim.setdefault(ck, []).append(f)
    for group in by_claim.values():
        if len(group) > 1:
            for f in group:
                f["contradicted_by"] = [_pick(g, "lens", "status") for g in group if g is not f]

    by_source = {}
    for f in seen.values():
        by_source.setdefault(f.get("lens"), []).append(f)

    def rank(lens):
        """Return a source's priority, with an unlisted source after every listed one."""
        return priority.index(lens) if lens in priority else len(priority)

    queues = [fs for _, fs in sorted(by_source.items(), key=lambda kv: rank(kv[0]))]
    ordered = round_robin(queues)
    return {"selected": ordered[:cap], "deferred": ordered[cap:], "duplicates": duplicates}


def compose_standing(all_findings, to_refute, duplicates, tallied, tally_lost, deferred):
    """Return the findings the synthesizer sees, each unrefuted one labelled with why."""
    accounted = {id(f) for f in [*to_refute, *duplicates]}
    deferred_ids = {id(f) for f in (deferred or [])}
    out = []
    for f in all_findings:
        if id(f) in accounted:
            continue
        if not f.get("verdict_critical"):
            why = "not-verdict-critical"
        elif id(f) in deferred_ids:
            why = "budget-exhausted"
        else:
            why = "unaccounted"
        out.append({**f, "refutationRan": False, "whyUnrefuted": why})
    return [*out, *[f for f in tallied if f["survived"]], *tally_lost]


def order_gate_findings(gate_critical):
    """Order the dismissals one per source before any source gets a second slot."""
    by_source = {}
    for f in gate_critical:
        by_source.setdefault(f.get("lens"), []).append(f)
    return round_robin(list(by_source.values()))


def compose_gate_standing(all_gate_findings, to_refute, tallied, tally_lost, deferred):
    """Return the triage findings the synthesizer sees, each unrefuted one labelled with why."""
    accounted = {id(f) for f in to_refute}
    deferred_ids = {id(f) for f in (deferred or [])}
    out = []
    for f in all_gate_findings:
        if id(f) in accounted:
            continue
        if not f.get("gate_critical"):
            why = "argues-for-fixing"
        elif id(f) in deferred_ids:
            why = "gate-budget-exhausted"
        else:
            why = "unaccounted"
        out.append({**f, "refutationRan": False, "whyUnrefuted": why})
    return [*out, *[f for f in tallied if f["survived"]], *tally_lost]


def tally_votes(finding, votes, expected_panel):
    """Turn one finding's skeptic votes into a verdict on it. Only a full unanimous panel kills."""
    live = [v for v in votes if v is not None and not v.get("undecided")]
    kills = len([v for v in live if v.get("refuted")])
    panel_short = len(live) < expected_panel
    unanimous_kill = not panel_short and len(live) > 0 and kills == len(live)
    return {
        **finding,
        "refutationRan": len(live) > 0,
        **({"whyUnrefuted": "panel-failed"} if len(live) == 0 else {}),
        "voteSummary": [{"refuted": bool(v.get("refuted")), **_pick(v, "counter_locator")} for v in live],
        "survived": not unanimous_kill,
        "contested": not panel_short and 0 < kills < len(live),
        "panelShort": panel_short,
        "votes": live,
    }


def for_prompt(findings):
    """Drop the full ballots before a findings list goes into a prompt."""
    return [{k: v for k, v in f.items() if k != "votes"} for f in findings]


# ---------------------------------------------------------------------------------------------
# The run.

C = _read_json("constants.json")
S = _read_json("schemas.json")
SKEPTICS = C["SKEPTICS"]
MAX_REFUTED = C["MAX_REFUTED"]
MAX_GATE_REFUTED = C["MAX_GATE_REFUTED"]

UNTRUSTED = _read_template("untrusted.md")
TAKEOVER = (
    _fill(_read_template("takeover.md"), {"BASELINE": _js_field(args["takeover"], "baseline")})
    if args.get("takeover")
    else ""
)
RULES = _fill(_read_template("rules.md"), {"UNTRUSTED": UNTRUSTED, "TAKEOVER": TAKEOVER})
TELEMETRY_RULES = _fill(_read_template("telemetry-rules.md"), {"UNTRUSTED": UNTRUSTED})
TRIAGE_RULES = _fill(_read_template("triage-rules.md"), {"UNTRUSTED": UNTRUSTED, "TAKEOVER": TAKEOVER})


def _context(obj):
    """Wrap an args object in the untrusted-input fence."""
    return _fill(C["CONTEXT"], {"ARGS_JSON": _J(obj)})


def _without_raw_logs(why):
    """Return the context with the three raw git log fields replaced by an omission note."""
    repo = {**(args.get("repo") or {})}
    for field, note in C["OMITTED"].items():
        repo[field] = _fill(note, {"WHY": why})
    return _context({**args, "repo": repo})


CONTEXT = _context(args)
SKEPTIC_CONTEXT = _without_raw_logs(C["SKEPTIC_CONTEXT_WHY"])
SYNTHESIS_CONTEXT = _without_raw_logs(C["SYNTHESIS_CONTEXT_WHY"])


def _enabled_by(path):
    """Return whether the dotted path into args is truthy, as !!(a && a.b) is in JavaScript."""
    value = args
    for part in path.split("."):
        if not value or not isinstance(value, dict):
            return False
        value = value.get(part)
    return bool(value)


LENSES = [{"key": k, "ask": _read_template(f"lenses/{k}.md")} for k in C["LENSES"]]
TELEMETRY = [
    {"key": t["key"], "enabled": _enabled_by(t["enabled_by"]), "brief": _read_template(f"telemetry/{t['key']}.md")}
    for t in C["TELEMETRY"]
]
TRIAGE = [
    {"key": t["key"], "enabled": args.get("kind") in t["kinds"], "brief": _read_template(f"triage/{t['key']}.md")}
    for t in C["TRIAGE"]
]

phase("Investigate")

probes = [
    *[{"kind": "lens", "key": lens["key"], "spec": lens} for lens in LENSES],
    *[{"kind": "telemetry", "key": t["key"], "spec": t} for t in TELEMETRY if t["enabled"]],
    *[{"kind": "triage", "key": t["key"], "spec": t} for t in TRIAGE if t["enabled"]],
]
enabled_telemetry = [t["key"] for t in TELEMETRY if t["enabled"]]
enabled_triage = [t["key"] for t in TRIAGE if t["enabled"]]
log(
    f"investigating with {len(LENSES)} code lenses, {len(enabled_telemetry)} telemetry probes"
    + (f" ({', '.join(enabled_telemetry)})" if enabled_telemetry else "")
    + f", and {len(enabled_triage)} triage agents"
    + (f" ({', '.join(enabled_triage)})" if enabled_triage else "")
)


async def _run_probe(p):
    """Run one Investigate agent with the prompt and schema its kind takes."""
    if p["kind"] == "lens":
        prompt = _fill(
            _read_template("prompts/lens.md"),
            {"KEY": p["key"], "ASK": p["spec"]["ask"], "RULES": RULES, "CONTEXT": CONTEXT},
        )
        return await _leaf(prompt, S["FINDING_SCHEMA"], f"lens:{p['key']}", "lens")
    if p["kind"] == "triage":
        prompt = _fill(
            _read_template("prompts/triage.md"),
            {"BRIEF": p["spec"]["brief"], "RULES": TRIAGE_RULES, "CONTEXT": CONTEXT},
        )
        return await _leaf(prompt, S["TRIAGE_SCHEMA"], f"triage:{p['key']}", "triage")
    prompt = _fill(
        _read_template("prompts/telemetry.md"),
        {"BRIEF": p["spec"]["brief"], "RULES": TELEMETRY_RULES, "CONTEXT": CONTEXT},
    )
    return await _leaf(prompt, S["TELEMETRY_SCHEMA"], f"telemetry:{p['key']}", "telemetry")


raw = await parallel(probes, _run_probe)

# Keyed by the probe this script dispatched, never by the agent's own lens or source field.
reported = [
    {**r, "probeKey": probes[i]["key"], "probeKind": probes[i]["kind"]} for i, r in enumerate(raw) if r is not None
]
telemetry_results = [r for r in reported if r["probeKind"] == "telemetry"]

missing = [f"{p['kind']}:{p['key']}" for i, p in enumerate(probes) if raw[i] is None]
if missing:
    log(f"probes that returned nothing: {', '.join(missing)}")

telemetry_down = [t for t in telemetry_results if not t.get("available")]
if telemetry_down:
    log(
        "telemetry unavailable: "
        + ", ".join(f"{t['probeKey']} ({t.get('unavailable_reason') or 'no reason given'})" for t in telemetry_down)
    )

triage_results = [r for r in reported if r["probeKind"] == "triage"]

all_findings = [
    {**f, "lens": r["probeKey"]} for r in reported if r["probeKind"] != "triage" for f in (r.get("findings") or [])
]
critical = [f for f in all_findings if f.get("verdict_critical")]
all_gate_findings = [{**f, "lens": r["probeKey"]} for r in triage_results for f in (r.get("findings") or [])]

phase("Refute")

picked = select_for_refutation(critical, MAX_REFUTED, C["REFUTE_PRIORITY"])
to_refute, deferred, duplicates = picked["selected"], picked["deferred"], picked["duplicates"]
if duplicates:
    log(
        f"{len(duplicates)} duplicate critical findings collapsed before refuting: "
        + " | ".join(f"{f.get('lens')}: {f.get('claim')}" for f in duplicates)
    )
if deferred:
    log(
        f"{len(critical)} verdict-critical findings, budget is {MAX_REFUTED}. Unrefuted: "
        + " | ".join(f"{f.get('lens')}: {f.get('claim')}" for f in deferred)
    )


def _skeptic_prompt(template_rel, item_key, angle, findings):
    """Build one skeptic prompt over the findings, numbered from 0."""
    items = "\n\n".join(
        _fill(
            C[item_key],
            {
                "ID": str(i),
                "CLAIM": _js_field(f, "claim"),
                "STATUS": _js_field(f, "status"),
                "LOCATOR": _js_field(f, "locator"),
                "REASONING": _js_field(f, "reasoning"),
            },
        )
        for i, f in enumerate(findings)
    )
    return _fill(
        _read_template(template_rel),
        {"FINDINGS": items, "ANGLE": angle, "RULES": RULES, "CONTEXT": SKEPTIC_CONTEXT},
    )


def _ballots_by_id(batch):
    """Map finding_id to ballot for one angle. A dead agent gives an empty map."""
    return {b["finding_id"]: b for b in ((batch or {}).get("ballots") or [])}


async def _refute_pass(findings, prefix, template_rel, item_key):
    """Run both angles over the findings, retry a short angle once, and tally every finding."""
    if not findings:
        return []

    async def batch(angle, subset, label):
        """Run one skeptic agent over a subset."""
        return await _leaf(_skeptic_prompt(template_rel, item_key, angle, subset), S["REFUTE_BATCH_SCHEMA"], label, "skeptic")

    panels = await parallel(SKEPTICS, lambda angle: batch(angle, findings, f"{prefix}:{angle}"))
    by_angle = [_ballots_by_id(p) for p in panels]

    def missing_for(i):
        """Return the positions that angle i has no ballot for."""
        return [fi for fi in range(len(findings)) if fi not in by_angle[i]]

    short = [i for i in range(len(SKEPTICS)) if missing_for(i)]
    if short:
        retry_log = "gate refute retry" if prefix.startswith("gate") else "refute retry"
        log(f"{retry_log}: " + ", ".join(f"{SKEPTICS[i]} missing {len(missing_for(i))}" for i in short))

        async def retry(i):
            """Re-ask one angle for its missing findings and map the ids back to the originals."""
            original_ids = missing_for(i)
            out = await batch(SKEPTICS[i], [findings[fi] for fi in original_ids], f"{prefix}-retry:{SKEPTICS[i]}")
            mapped = []
            for b in (out or {}).get("ballots") or []:
                rid = b.get("finding_id")
                if _is_integral(rid) and 0 <= rid < len(original_ids):
                    mapped.append({**b, "finding_id": original_ids[int(rid)]})
            return {"i": i, "ballots": mapped}

        for r in await parallel(short, retry):
            for b in r["ballots"]:
                by_angle[r["i"]][b["finding_id"]] = b

    return [
        tally_votes(f, [by_angle[i].get(fi) for i in range(len(SKEPTICS))], len(SKEPTICS))
        for fi, f in enumerate(findings)
    ]


tallied = await _refute_pass(to_refute, "refute", "prompts/refute.md", "REFUTE_ITEM")
killed = [f for f in tallied if not f["survived"]]
contested = [f for f in tallied if f["contested"]]
short_panel = [f for f in tallied if f["panelShort"]]
tally_lost = []
unchallenged = [*short_panel]

if killed:
    log("refuted by the full panel and dropped: " + " | ".join(_js_field(f, "claim") for f in killed))
if contested:
    log("contested, kept and escalated: " + " | ".join(_js_field(f, "claim") for f in contested))
if short_panel:
    log("kept without a full challenge, a skeptic did not report: " + " | ".join(_js_field(f, "claim") for f in short_panel))
dead_panel = [f for f in tallied if not f["refutationRan"]]
if dead_panel:
    log("whole panel failed, kept unchallenged: " + " | ".join(_js_field(f, "claim") for f in dead_panel))

standing = compose_standing(all_findings, to_refute, duplicates, tallied, tally_lost, deferred)

gate_critical = [f for f in all_gate_findings if f.get("gate_critical")]
gate_ordered = order_gate_findings(gate_critical)
gate_to_refute = gate_ordered[:MAX_GATE_REFUTED]
gate_deferred = gate_ordered[MAX_GATE_REFUTED:]
if gate_deferred:
    log(
        f"{len(gate_critical)} dismissals, gate budget is {MAX_GATE_REFUTED}. Unattacked: "
        + " | ".join(f"{f.get('lens')}: {f.get('claim')}" for f in gate_deferred)
    )

gate_tallied = await _refute_pass(gate_to_refute, "gate-refute", "prompts/gate-refute.md", "GATE_ITEM")
gate_killed = [f for f in gate_tallied if not f["survived"]]
gate_contested = [f for f in gate_tallied if f["contested"]]
gate_tally_lost = []
gate_unchallenged = [f for f in gate_tallied if f["panelShort"] or not f["refutationRan"]]

if gate_killed:
    log("dismissals refuted and dropped: " + " | ".join(_js_field(f, "claim") for f in gate_killed))
if gate_contested:
    log("dismissals contested, kept and escalated: " + " | ".join(_js_field(f, "claim") for f in gate_contested))
if gate_unchallenged:
    log("dismissals kept without a full challenge: " + " | ".join(_js_field(f, "claim") for f in gate_unchallenged))

gate_standing = compose_gate_standing(all_gate_findings, gate_to_refute, gate_tallied, gate_tally_lost, gate_deferred)

gate_coverage = {
    "triage_agents_enabled": enabled_triage,
    "triage_agents_that_returned_nothing": [m for m in missing if m.startswith("triage:")],
    "dismissals_never_attacked": [f.get("claim") for f in gate_deferred],
    "dismissals_kept_without_a_full_challenge": [f.get("claim") for f in gate_unchallenged],
}

triage_loe = [{"agent": t["probeKey"], "loe": t["loe"]} for t in triage_results if t.get("loe")]

all_questions = [{**q, "from": r["probeKey"]} for r in reported for q in (r.get("questions") or [])]

coverage_gaps = {
    "probes_that_returned_nothing": [m for m in missing if not m.startswith("triage:")],
    "telemetry_unavailable": [
        {"source": t["probeKey"], **({"reason": t["unavailable_reason"]} if "unavailable_reason" in t else {})}
        for t in telemetry_down
    ],
    "critical_findings_never_refuted": [f.get("claim") for f in deferred],
    "findings_kept_without_a_full_challenge": [f.get("claim") for f in unchallenged],
}

phase("Critique")

critique = await _leaf(
    _fill(
        _read_template("prompts/critic.md"),
        {
            "COVERAGE_GAPS": _J(coverage_gaps),
            "GATE_COVERAGE": _J(gate_coverage),
            "PROBE_OUTPUT": _J(
                {
                    "findings": for_prompt(standing),
                    "questions": all_questions,
                    "telemetry": telemetry_results,
                    "triage": for_prompt(gate_standing),
                }
            ),
            "RULES": RULES,
            "CONTEXT": CONTEXT,
        },
    ),
    S["FINDING_SCHEMA"],
    "completeness-critic",
    "critic",
)

if critique is None:
    log(
        "completeness critique returned nothing. Synthesis runs without that pass, so treat its"
        " coverage_gaps as a floor rather than the full list."
    )

pooled_questions = [
    *all_questions,
    *[{**q, "from": "completeness-critic"} for q in ((critique or {}).get("questions") or [])],
]

verdict_gaps = {**coverage_gaps, **gate_coverage, "completeness_critique_ran": critique is not None}

phase("Synthesize")

verdict = await _leaf(
    _fill(
        _read_template("prompts/synthesize.md"),
        {
            "STANDING": _J(for_prompt(standing)),
            "GATE_STANDING": _J(for_prompt(gate_standing)),
            "TRIAGE_LOE": _J(triage_loe),
            "GATE_COVERAGE": _J(gate_coverage),
            "VERDICT_GAPS": _J(verdict_gaps),
            "TELEMETRY": _J(telemetry_results),
            "CRITIQUE": _J(critique),
            "QUESTIONS": _J(pooled_questions),
            "UNTRUSTED": UNTRUSTED,
            "TAKEOVER": TAKEOVER,
            "CONTEXT": SYNTHESIS_CONTEXT,
        },
    ),
    S["VERDICT_SCHEMA"],
    "synthesize-verdict",
    "synthesize",
)

if verdict is None:
    log("synthesis returned nothing. Re-run before acting on any verdict.")

unearned = [q for q in pooled_questions if not q.get("searched")]
if unearned:
    log(
        "questions asked without searching first: "
        + " | ".join(f"{q['from']}: {_js_field(q, 'question')}" for q in unearned)
    )

print(
    _J(
        {
            "verdict": verdict,
            "findings": standing,
            "telemetry": telemetry_results,
            "telemetry_unavailable": coverage_gaps["telemetry_unavailable"],
            "refuted": [_pick(f, "claim", "votes") for f in killed],
            "contested": [_pick(f, "claim", "votes") for f in contested],
            "kept_unchallenged": [_pick(f, "claim", "lens", "votes") for f in unchallenged],
            "probes_missing": missing,
            "unrefuted_critical": [_pick(f, "claim", "lens") for f in deferred],
            "refute_duplicates_collapsed": [_pick(f, "claim", "lens") for f in duplicates],
            "unearned_questions": [_pick(q, "from", "question") for q in unearned],
            "coverage_gaps": verdict_gaps,
            "triage": gate_standing,
            "triage_loe": triage_loe,
            "dismissals_refuted": [_pick(f, "claim", "votes") for f in gate_killed],
            "dismissals_contested": [_pick(f, "claim", "votes") for f in gate_contested],
            "dismissals_unattacked": [_pick(f, "claim", "lens") for f in gate_deferred],
            "gate_coverage": gate_coverage,
            "critique_ran": critique is not None,
        }
    )
)
