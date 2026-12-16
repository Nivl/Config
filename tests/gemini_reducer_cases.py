"""Runs the tallyVotes cases of tests/work_on_validation_test.sh through the Python reducer.

Usage: python3 -I gemini_reducer_cases.py <work_on_validate.py> <constants.json>

The engine runs a whole workflow when executed, so this parses it and executes only the pure
function definitions, the way the JS test cuts tallyVotes out with awk. It prints one name=value
line per case, in the format the JS probe in tests/gemini_workflows_test.sh prints, so the two
outputs can be compared line for line.
"""

import ast
import json
import sys

PURE = {"_norm", "_pick", "round_robin", "select_for_refutation", "compose_standing", "tally_votes"}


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
    select = ns["select_for_refutation"]
    compose = ns["compose_standing"]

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
    print("dead_panel_why=" + tally(f, [None, None], 2)["whyUnrefuted"])
    print("live_panel_why=" + b("whyUnrefuted" not in tally(f, [keep, keep], 2)))

    def c(lens, claim, locator, status="confirmed"):
        """Build one verdict-critical finding."""
        return {"lens": lens, "claim": claim, "locator": locator, "status": status, "verdict_critical": True}

    def sel(arr, cap):
        """Summarize one selection as picked, deferred and duplicate count."""
        r = select(arr, cap, priority)
        return (
            "|".join(x["lens"] + ":" + x["claim"] for x in r["selected"]),
            "|".join(x["lens"] + ":" + x["claim"] for x in r["deferred"]),
            len(r["duplicates"]),
        )

    dup = sel(
        [
            c("reproduce", "tax applied twice", "tax.ts:88"),
            c("claim-audit", "TAX APPLIED TWICE", " tax.ts:88 "),
            c("solution-feasibility", "tax applied twice", "tax.ts:88"),
            c("datadog", "stopped when 812 merged", "query:1"),
        ],
        4,
    )
    print("dup_picked=" + dup[0])
    print("dup_count=" + str(dup[2]))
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
    print("floor_picked=" + floor[0])
    print("floor_deferred=" + floor[1])
    contra = select(
        [c("reproduce", "tax applied twice", "tax.ts:88", "confirmed"), c("claim-audit", "tax applied twice", "tax.ts:88", "refuted")],
        6,
        priority,
    )
    print("contra_kept=" + str(len(contra["selected"])))
    print("contra_dupes=" + str(len(contra["duplicates"])))
    print(
        "contra_flagged="
        + ",".join(x["lens"] + ":" + x["status"] for x in contra["selected"][0].get("contradicted_by", []))
    )
    print("contra_not_agreement=" + b("also_reported_by" not in contra["selected"][0]))
    dup_a = c("reproduce", "same claim", "same:1")
    dup_b = c("claim-audit", "same claim", "same:1")
    all_f = [dup_a, dup_b]
    picked = select(all_f, 6, priority)
    refuted = [tally(x, [kill, kill], 2) for x in picked["selected"]]
    print("standing_after_refuted_dup=" + str(len(compose(all_f, picked["selected"], picked["duplicates"], refuted, [], None))))
    survived = [tally(x, [keep, keep], 2) for x in picked["selected"]]
    print("standing_after_survived_dup=" + str(len(compose(all_f, picked["selected"], picked["duplicates"], survived, [], None))))


main()
