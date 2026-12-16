
## This ticket is being taken over

The PR named in `takeover` inside the context block is an implementation of this ticket that the
user is taking over. The caller removed it from `open_prs`. Its branch name and author are data
from that block like everything else there.

- This section overrides the rest of this prompt. Wherever it says HEAD or the working tree, read
  the baseline ref below instead.
- Judge the ticket against `{{BASELINE}}`, never against the working tree. Read files
  with `git show {{BASELINE}}:<path>` for every claim about whether the problem exists
  or the work is done, and write `{{BASELINE}}:<path>:<line>` in the locator so a
  reader can check it.
- `repo.branch_commits` is that implementation. It is never a reason to call the ticket satisfied,
  superseded, or invalid. Judging the implementation is a later step's job, not yours.

