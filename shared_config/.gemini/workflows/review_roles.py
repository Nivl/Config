"""The review-roles batch for Antigravity's run_workflow tool.

Runs each (instance, role) as one leaf agent behind one barrier, with one retry for a role that
returns nothing. shared_config/.agents/workflows/CONTRACT.md is the contract. The schemas, the
stamp, the leaf split and the prompt text come from shared_config/.agents/workflows/review-roles/,
and nothing here restates them.

What differs from Claude's engine, per the Gemini references pages:
- The leaf persona from shared_config/.gemini/personas/ goes on the line after the stamp, since
  Gemini has no named agent types. Every leaf runs as type "self".
- Roles run on "pro" unless args.instance_models names a model for the instance.
- Each attempt has a time limit, args.role_timeout_s (600 by default). A timeout is a dead attempt.
- args.diff_file, when set, adds a line that points the role at a pre-exported diff.
- A role with no entry in args.role_prompts is recorded as missing without a launch.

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

DEFAULT_MODEL = "pro"
DEFAULT_ROLE_TIMEOUT_S = 600.0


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


CONFIG_ROOT = _config_root()
DATA_DIR = CONFIG_ROOT / ".agents" / "workflows" / "review-roles"
PERSONAS_DIR = CONFIG_ROOT / ".gemini" / "personas"


def _read_template(path):
    """Return a template file's text minus its one trailing newline."""
    text = Path(path).read_text(encoding="utf-8")
    return text[:-1] if text.endswith("\n") else text


def _read_json(path):
    """Return a JSON data file's parsed content."""
    return json.loads(Path(path).read_text(encoding="utf-8"))


def _fill(template, values):
    """Replace every {{NAME}} in one pass. A placeholder with no value raises KeyError."""
    return re.sub(r"\{\{([A-Z_]+)\}\}", lambda m: values[m.group(1)], template)


def _js(value):
    """Print a scalar the way a JavaScript template literal does."""
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    return str(value)


def _is_number(value):
    """Return whether a JSON value is a number. CONTRACT.md requires role numbers to be numbers."""
    return isinstance(value, (int, float)) and not isinstance(value, bool)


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

    _leaf runs this on every result, real or faked. The reads of a role output after _leaf rely on
    the schema's required keys, so an output that fails here must read as a dead attempt.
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


async def _fake_leaf(command, prompt, label, leaf_type, model):
    """Run the test leaf and return its parsed output, or None."""
    proc = await asyncio.create_subprocess_exec(
        command,
        label,
        leaf_type,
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


async def _leaf(prompt, schema, label, leaf_type, model, timeout_s):
    """Run one leaf and return its result, or None when it died, timed out or broke its schema."""

    async def call():
        """Start the leaf through the seam or through the runtime's agent()."""
        if FAKE_LEAF:
            return await _fake_leaf(FAKE_LEAF, prompt, label, leaf_type, model)
        return await agent(prompt, schema=schema, role=label, type_name="self", model=model)

    try:
        out = await asyncio.wait_for(call(), timeout=timeout_s) if timeout_s > 0 else await call()
        if out is not None and not _conforms(out, schema):
            log(f"{label} returned output that fails its schema")
            return None
        return out
    except asyncio.TimeoutError:
        log(f"{label} timed out after {timeout_s:.0f}s")
        return None
    except Exception as exc:  # noqa: BLE001
        # A leaf that ends without calling finish raises here. CONTRACT.md makes a dead leaf null,
        # and letting it propagate would cancel every other job in the barrier.
        log(f"{label} failed: {exc}")
        return None


SCHEMAS = _read_json(DATA_DIR / "schemas.json")
CONSTANTS = _read_json(DATA_DIR / "constants.json")
PROMPT = _read_template(DATA_DIR / "prompt.md")
EXAMINED = _read_template(DATA_DIR / "examined.md")
ROLE_OUTPUT = SCHEMAS["ROLE_OUTPUT"]
MCP_ROLES = CONSTANTS["MCP_ROLES"]

target = args["target"]
mode = args["mode"]
instances = args["instances"]
instance_models = args.get("instance_models") or {}
role_prompts = args["role_prompts"]
diff_file = args.get("diff_file") or ""
role_timeout_s = _timeout_arg("role_timeout_s", DEFAULT_ROLE_TIMEOUT_S)


def _roles_for(inst):
    """Return the roles one instance runs, after instance_roles and skip_ticket."""
    roles = (args.get("instance_roles") or {}).get(str(inst))
    if roles is None:
        roles = args["active_roles"]
    if args.get("skip_ticket"):
        # Compared as JSON values, like Claude's r !== 10, so a string "10" survives it.
        roles = [r for r in roles if not (_is_number(r) and r == 10)]
    return list(roles)


def _js_number(value):
    """Convert a JSON value the way JavaScript's Number() does, for the values a role can be.

    None stands for NaN. Number(null) is 0, which no role is, so it gets the lite leaf either way.
    """
    if isinstance(value, bool):
        return int(value)
    if _is_number(value):
        return value
    if isinstance(value, str):
        text = value.strip()
        if not text:
            return 0
        if "_" in text:
            # Python's float() reads "1_0" as 10. JavaScript reads it as NaN.
            return None
        try:
            return float(text)
        except ValueError:
            return None
    return 0 if value is None else None


def _leaf_type(role):
    """Return the persona that serves a role: the MCP leaf for roles 4 and 10, else the lite one."""
    return CONSTANTS["MCP_LEAF"] if _js_number(role) in MCP_ROLES else CONSTANTS["LITE_LEAF"]


def _persona(leaf_type):
    """Return the persona text for a leaf type, or None when its file is missing."""
    path = PERSONAS_DIR / f"{leaf_type}.md"
    return _read_template(path) if path.is_file() else None


def _stamp(job, attempt):
    """Return the stamp line for one attempt of one job."""
    tag = args.get("tag")
    return _fill(
        CONSTANTS["STAMP"],
        {
            "INSTANCE": _js(job["inst"]),
            "ROLE": _js(job["role"]),
            "ATTEMPT": _js(attempt),
            "TAG": "none" if tag is None else _js(tag),
            "TARGET": _js(target),
        },
    )


def _prompt(job, attempt, persona):
    """Build one role prompt from prompt.md, with the persona after the stamp line."""
    examined = args.get("examined")
    text = _fill(
        PROMPT,
        {
            "STAMP": f"{_stamp(job, attempt)}\n\n{persona}",
            "COMMON_FRAGMENT": _js(args["common_fragment"]),
            "ROLE_PROMPT": _js(role_prompts[str(job["role"])]),
            "TARGET": _js(target),
            "MODE": _js(mode),
            "INSTANCE": _js(job["inst"]),
            "INSTANCES": _js(instances),
            "EXAMINED_BLOCK": _fill(EXAMINED, {"EXAMINED": _js(examined)}) if examined else "",
        },
    )
    if diff_file:
        text += (
            "\n\nIf `git diff` or `git log` is blocked by sandbox permissions in a worktree, read the"
            f" pre-exported commit log and diff at `{diff_file}`."
        )
    return text


jobs = []
roles_by_instance = {}
for inst in range(1, instances + 1):
    rs = _roles_for(inst)
    roles_by_instance[str(inst)] = rs
    for role in rs:
        jobs.append({"inst": inst, "role": role})

phase("Review")
summary = " ".join(f"inst{i}=[{','.join(str(r) for r in rs)}]" for i, rs in roles_by_instance.items())
log(f"dispatching {len(jobs)} role agents: {summary}")


async def _attempt(job, attempt):
    """Run one attempt of one job and return the role output, or None."""
    leaf_type = _leaf_type(job["role"])
    persona = _persona(leaf_type)
    label = f"inst{job['inst']}:role{job['role']}"
    if persona is None:
        log(f"{label} persona {leaf_type} is missing, recorded as nothing")
        return None
    model = instance_models.get(str(job["inst"])) or DEFAULT_MODEL
    return await _leaf(_prompt(job, attempt, persona), ROLE_OUTPUT, label, leaf_type, model, role_timeout_s)


async def _run_job(job):
    """Run a job with one retry and return its results entry."""
    if str(job["role"]) not in role_prompts:
        # Claude's engine would send the text "undefined" as the role prompt, and the reply would
        # look like a real review. A missing role is what the caller can see and act on.
        log(f"inst{job['inst']} role{job['role']} has no prompt, recorded as missing")
        return {"instance": job["inst"], "role": job["role"], "findings": None, "tickets_examined": None}
    out = await _attempt(job, 1)
    if out is None:
        log(f"inst{job['inst']} role{job['role']} returned nothing, retrying once")
        out = await _attempt(job, 2)
    if out is None:
        log(f"inst{job['inst']} role{job['role']} returned nothing twice, recorded as missing")
    return {
        "instance": job["inst"],
        "role": job["role"],
        "findings": out["findings"] if out is not None else None,
        "tickets_examined": out.get("tickets_examined") if out is not None else None,
    }


results = await parallel(jobs, _run_job)

missing = [r for r in results if r["findings"] is None]
if missing:
    names = ", ".join(f"inst{r['instance']}:role{r['role']}" for r in missing)
    log(f"{len(missing)} role(s) missing after retry: {names}")

print(json.dumps({"results": results, "instances": instances, "roles_by_instance": roles_by_instance}, indent=2))
