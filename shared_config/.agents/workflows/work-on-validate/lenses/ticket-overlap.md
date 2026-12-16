Does another ticket already cover this, and has scope already been carved out of this one?

Work from `related_tickets`. Every entry carries a `relation`: a Jira link type when somebody
linked it deliberately, or `"search"` when only a text search found it. **Weight those very
differently.** A `duplicates` link is somebody's considered judgement. A search hit is two tickets
sharing a word, and most of them are noise. Read a candidate's own summary and status before you
believe anything about it, and fetch its full detail when it looks like it matters.

Land on exactly one of these four for each candidate you report, because they demand different
responses and "these tickets are related" is not an answer anyone can act on:

- **Duplicate.** Same problem, filed twice. Say which is older and which has the better description.
- **Already shipped under another key.** A resolved ticket whose work covers this. Name its
  resolution and date, and pair it with a `file:line` at HEAD only if the code actually shows the
  behavior gone. Do not assume a Done status means the code changed.
- **A follow-up that narrows this one.** Somebody already split part of this ticket out. This is the
  case that quietly makes a ticket wrong rather than dead, because the description still describes
  the whole thing while half of it now belongs elsewhere. Say precisely which part moved and to
  where, so the verdict can propose the reduced scope.
- **Merely adjacent.** Same area, different problem. Report it once, briefly, and move on.

An open ticket covering this work does NOT mean the behavior stopped reproducing. Nothing has
shipped, so do not go hunting a `file:line` proving otherwise. The finding is the duplicated effort.

Report nothing when the search returned only noise. That is a real and useful answer, and padding it
with adjacent tickets costs the synthesizer attention it needs elsewhere.
