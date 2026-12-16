"""Stand-in for the Antigravity run_workflow runtime, for tests/gemini_workflows_test.sh.

Usage: python3 -I gemini_workflow_runtime.py <script.py> <args.json>

It gives the script the globals the runtime injects (args, log, phase, parallel and agent) and
runs it with top-level await, the way the runtime does. log() and phase() lines go to stderr. What
the script prints goes to stdout.

agent() stands in for a real launch. When GEMINI_RUNTIME_AGENT_REPLIES names a JSON file that maps
labels to replies, agent() returns the reply for its role label, or raises for a label the file
lacks. That is how a test reaches the engine's non-fake path. Without the file agent() raises,
because a test that set MELVIN_WORKFLOW_FAKE_LEAF must never get here.
"""

import ast
import asyncio
import json
import os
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


async def agent(_prompt, schema=None, role=None, type_name=None, model=None):
    """Return the canned reply for this label, or raise when there is none."""
    replies_path = os.environ.get("GEMINI_RUNTIME_AGENT_REPLIES")
    if not replies_path:
        raise RuntimeError("agent() was called. The fake leaf seam was not used.")
    with open(replies_path, encoding="utf-8") as fh:
        replies = json.load(fh)
    if role not in replies:
        raise RuntimeError(f"no canned reply for {role}")
    return replies[role]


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
