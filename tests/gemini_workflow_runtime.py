"""Stand-in for the Antigravity run_workflow runtime, for tests/gemini_workflows_test.sh.

Usage: python3 -I gemini_workflow_runtime.py <script.py> <args.json>

It gives the script the globals the runtime injects (args, log, phase, parallel and agent) and
runs it with top-level await, the way the runtime does. log() and phase() lines go to stderr. What
the script prints goes to stdout. agent() raises, because a test drives the leaves through
MELVIN_WORKFLOW_FAKE_LEAF and a real launch would mean the seam was skipped.
"""

import ast
import asyncio
import json
import sys


def log(*parts):
    """Write one log line to stderr, as the runtime adds one to the workflow output."""
    print("LOG", *parts, file=sys.stderr)


def phase(name):
    """Record a phase change on stderr."""
    print("PHASE", name, file=sys.stderr)


async def parallel(items, fn):
    """Await fn(item) for every item concurrently and return the results in item order."""
    return list(await asyncio.gather(*(fn(item) for item in items)))


def agent(*_args, **_kwargs):
    """Fail the run, since no test may reach a real leaf."""
    raise RuntimeError("agent() was called. The fake leaf seam was not used.")


async def main():
    """Compile the script with top-level await allowed and run it with the injected globals."""
    script_path, args_path = sys.argv[1], sys.argv[2]
    with open(args_path, encoding="utf-8") as fh:
        script_args = json.load(fh)
    with open(script_path, encoding="utf-8") as fh:
        source = fh.read()
    code = compile(source, script_path, "exec", flags=ast.PyCF_ALLOW_TOP_LEVEL_AWAIT)
    scope = {
        "__name__": "__workflow__",
        "__file__": script_path,
        "args": script_args,
        "log": log,
        "phase": phase,
        "parallel": parallel,
        "agent": agent,
    }
    # The code is the repo's own engine script, compiled above. eval is how a top-level-await
    # code object is run, since exec cannot return the coroutine it produces.
    result = eval(code, scope)
    if asyncio.iscoroutine(result):
        await result


asyncio.run(main())
