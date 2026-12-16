The branch is missing every commit in `HEAD..origin/<default>`. Did any of them
already change the behavior this ticket is about?

Work from `repo.missing_commits` and `merged_prs`. Read the actual diffs of the commits that
touch paths the ticket implicates (`git show <sha>`). A commit touching an adjacent file is not
a fix, and you should distinguish "changed nearby" from "fixed this".

Also answer whether this branch needs rebasing onto `origin/<default>` before any work starts,
and say what breaks if it does not.
