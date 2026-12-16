"""Runs the reducer cases of tests/work_on_validation_test.sh through the Python reducer.

Usage: python3 -I gemini_reducer_cases.py <work_on_validate.py> <constants.json>

The engine runs a whole workflow when executed, so this parses it and executes only the pure
function definitions, the way the JS test cuts the reducers out with awk. It prints one name=value
line per case, in the order and format of the JS test's PROBE block, which
tests/gemini_workflows_test.sh runs against the JS reducers so the two outputs compare line for line.
"""

import ast
import json
import sys

PURE = {
    "_norm",
    "_pick",
    "round_robin",
    "select_for_refutation",
    "compose_standing",
    "tally_votes",
    "order_gate_findings",
    "compose_gate_standing",
}


def load(path):
    """Return a namespace holding the engine's pure functions and nothing else."""
    with open(path, encoding="utf-8") as fh:
        tree = ast.parse(fh.read(), path)
    keep = [n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name in PURE]
    found = {n.name for n in keep}
    if found != PURE:
        raise SystemExit(f"missing pure functions: {sorted(PURE - found)}")
    module = ast.Module(body=keep, type_ignores=[])
    scope = {}
    exec(compile(module, path, "exec"), scope)
    return scope


def b(value):
    """Print a boolean the way JavaScript's String() does."""
    return "true" if value else "false"


def main():
    """Run every case and print its result."""
    ns = load(sys.argv[1])
    with open(sys.argv[2], encoding="utf-8") as fh:
        priority = json.load(fh)["REFUTE_PRIORITY"]
    tally = ns["tally_votes"]
    compose = ns["compose_standing"]
    order_gate = ns["order_gate_findings"]
    compose_gate = ns["compose_gate_standing"]

    def select(arr, cap):
        """Call select_for_refutation with the priority table, as the JS reads REFUTE_PRIORITY."""
        return ns["select_for_refutation"](arr, cap, priority)

    f = {"claim": "c", "verdict_critical": True}
    kill = {"refuted": True}
    keep = {"refuted": False}

    def out(votes, panel):
        """Summarize one tally as survived,contested,panelShort,refutationRan."""
        r = tally(f, votes, panel)
        return ",".join(b(r[k]) for k in ("survived", "contested", "panelShort", "refutationRan"))

    print("both_refute=" + out([kill, kill], 2))
    print("both_keep=" + out([keep, keep], 2))
    print("split=" + out([kill, keep], 2))
    print("split_reversed=" + out([keep, kill], 2))
    print("one_dead_refutes=" + out([None, kill], 2))
    print("one_dead_keeps=" + out([keep, None], 2))
    print("both_dead=" + out([None, None], 2))
    print("claim_preserved=" + tally(f, [keep, keep], 2)["claim"])
    print("votes_exclude_null=" + str(len(tally(f, [None, keep], 2)["votes"])))

    dunno = {"refuted": True, "undecided": True}
    print("both_undecided=" + out([dunno, dunno], 2))
    print("one_undecided_one_kill=" + out([dunno, kill], 2))
    print("undecided_not_in_votes=" + str(len(tally(f, [dunno, keep], 2)["votes"])))

    def c(lens, claim, locator, status="confirmed"):
        """Build one verdict-critical finding."""
        return {"lens": lens, "claim": claim, "locator": locator, "status": status, "verdict_critical": True}

    def sel(arr, cap):
        """Summarize one selection as picked, deferred and duplicate count."""
        r = select(arr, cap)
        return {
            "picked": "|".join(x["lens"] + ":" + x["claim"] for x in r["selected"]),
            "deferred": "|".join(x["lens"] + ":" + x["claim"] for x in r["deferred"]),
            "dupes": len(r["duplicates"]),
        }

    dup = sel(
        [
            c("reproduce", "tax applied twice", "tax.ts:88"),
            c("claim-audit", "TAX APPLIED TWICE", " tax.ts:88 "),
            c("solution-feasibility", "tax applied twice", "tax.ts:88"),
            c("datadog", "stopped when 812 merged", "query:1"),
        ],
        4,
    )
    print("dup_picked=" + dup["picked"])
    print("dup_count=" + str(dup["dupes"]))

    starve = sel(
        [
            c("reproduce", "a", "l1"),
            c("merged-delta", "b", "l2"),
            c("open-pr-overlap", "c", "l3"),
            c("blast-radius", "d", "l4"),
            c("solution-feasibility", "e", "l5"),
            c("claim-audit", "f", "l6"),
            c("datadog", "g", "l7"),
        ],
        6,
    )
    print("starve_has_datadog=" + b("datadog:g" in starve["picked"]))
    print("starve_first=" + starve["picked"].split("|")[0])
    print("starve_deferred=" + starve["deferred"])

    floor = sel(
        [
            c("blast-radius", "a", "l1"),
            c("solution-feasibility", "b", "l2"),
            c("claim-audit", "c", "l3"),
            c("reproduce", "d", "l4"),
            c("merged-delta", "e", "l5"),
            c("open-pr-overlap", "f", "l6"),
            c("ticket-overlap", "g", "l7"),
            c("amplitude", "h", "l8"),
            c("datadog", "i", "l9"),
        ],
        6,
    )
    print("floor_picked=" + floor["picked"])
    print("floor_deferred=" + floor["deferred"])

    hog = sel(
        [
            c("reproduce", "a", "l1"),
            c("reproduce", "b", "l2"),
            c("reproduce", "c", "l3"),
            c("reproduce", "d", "l4"),
            c("datadog", "e", "l5"),
        ],
        4,
    )
    print("hog_picked=" + hog["picked"])

    few = sel([c("reproduce", "a", "l1"), c("datadog", "b", "l2")], 4)
    print("few_picked=" + few["picked"])
    print("few_deferred=[" + few["deferred"] + "]")

    none = sel([], 4)
    print("none_picked=[" + none["picked"] + "]")

    contra = select(
        [c("reproduce", "tax applied twice", "tax.ts:88", "confirmed"), c("claim-audit", "tax applied twice", "tax.ts:88", "refuted")],
        6,
    )
    print("contra_kept=" + str(len(contra["selected"])))
    print("contra_dupes=" + str(len(contra["duplicates"])))
    print("contra_flagged=" + ",".join(x["lens"] + ":" + x["status"] for x in contra["selected"][0].get("contradicted_by", [])))
    print("contra_not_agreement=" + b("also_reported_by" not in contra["selected"][0]))

    agree = select([c("reproduce", "same", "l1", "confirmed"), c("claim-audit", "same", "l1", "confirmed")], 6)
    print("agree_kept=" + str(len(agree["selected"])))
    print("agree_no_contradiction=" + b("contradicted_by" not in agree["selected"][0]))

    print("dead_panel_why=" + tally(f, [None, None], 2)["whyUnrefuted"])
    print("live_panel_why=" + b("whyUnrefuted" not in tally(f, [keep, keep], 2)))

    also = select([c("reproduce", "x", "l1"), c("claim-audit", "x", "l1")], 4)
    print("also_reported=" + ",".join(also["selected"][0].get("also_reported_by", [])))

    dup_a = c("reproduce", "same claim", "same:1")
    dup_b = c("claim-audit", "same claim", "same:1")
    all_f = [dup_a, dup_b]
    picked = select(all_f, 6)
    refuted = [tally(x, [kill, kill], 2) for x in picked["selected"]]
    print("standing_after_refuted_dup=" + str(len(compose(all_f, picked["selected"], picked["duplicates"], refuted, [], None))))
    survived = [tally(x, [keep, keep], 2) for x in picked["selected"]]
    print("standing_after_survived_dup=" + str(len(compose(all_f, picked["selected"], picked["duplicates"], survived, [], None))))

    spare = c("blast-radius", "untouched", "l9")
    with_spare = compose([dup_a, dup_b, spare], picked["selected"], picked["duplicates"], survived, [], [spare])
    untouched = [x for x in with_spare if x["claim"] == "untouched"][0]
    print("spare_kept=" + str(len(with_spare)))
    print("spare_unrefuted=" + b(untouched["refutationRan"]))
    print("spare_why=" + untouched["whyUnrefuted"])

    plain = {"lens": "blast-radius", "claim": "ordinary", "locator": "l8", "verdict_critical": False}
    with_plain = compose([plain], [], [], [], [], [])
    print("plain_why=" + with_plain[0]["whyUnrefuted"])
    print("plain_kept=" + str(len(with_plain)))

    orphan_critical = c("reproduce", "critical but unaccounted", "l7")
    print("orphan_why=" + compose([orphan_critical], [], [], [], [], [])[0]["whyUnrefuted"])

    def g(lens, claim, gate_critical=True):
        """Build one triage finding."""
        return {"lens": lens, "claim": claim, "locator": "l", "status": "confirmed", "gate_critical": gate_critical}

    gate_order = order_gate(
        [
            g("reachability", "flag is off in prod"),
            g("reachability", "no callers outside tests"),
            g("fix-cost", "three files plus a backfill"),
        ]
    )
    print("gate_order=" + "|".join(x["lens"] + ":" + x["claim"] for x in gate_order))
    print("gate_order_empty=[" + "|".join(x["claim"] for x in order_gate([])) + "]")

    for_fixing = g("reachability", "live and reached by every request", False)
    gate_plain = compose_gate([for_fixing], [], [], [], [])
    print("gate_plain_why=" + gate_plain[0]["whyUnrefuted"])
    print("gate_plain_ran=" + b(gate_plain[0]["refutationRan"]))

    spared = g("fix-cost", "a month of work")
    print("gate_spare_why=" + compose_gate([spared], [], [], [], [spared])[0]["whyUnrefuted"])

    killed_gate = g("reachability", "dead code")
    killed_tally = tally(killed_gate, [kill, kill], 2)
    print("gate_killed_count=" + str(len(compose_gate([killed_gate], [killed_gate], [killed_tally], [], []))))

    held_gate = g("fix-cost", "needs a migration")
    held_tally = tally(held_gate, [keep, keep], 2)
    gate_held = compose_gate([held_gate], [held_gate], [held_tally], [], [])
    print("gate_held_count=" + str(len(gate_held)))
    print("gate_held_ran=" + b(gate_held[0]["refutationRan"]))

    orphan_gate = g("fix-cost", "dismissive but unaccounted")
    print("gate_orphan_why=" + compose_gate([orphan_gate], [], [], [], [])[0]["whyUnrefuted"])


main()
