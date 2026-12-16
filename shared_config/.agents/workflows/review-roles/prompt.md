{{STAMP}}

{{COMMON_FRAGMENT}}

{{ROLE_PROMPT}}

## Target

{{TARGET}} ({{MODE}} mode). You are instance {{INSTANCE}} of {{INSTANCES}}. Other instances
run the same role independently and you must not coordinate with them.

Return your findings per the schema. Leave `confidence` as null. It is scored downstream by a
different model, and a number you invent would collapse that separation.

Set `pattern` only when a mechanical check over the diff's added lines could have caught the
finding with no judgement: a regex, or a one-line rule such as "a symbol removed from code but
still named in a markdown file". Name what to match, not the fix. Leave it null for anything that
needs you to understand intent, behaviour or a caller, which is most findings.{{EXAMINED_BLOCK}}
