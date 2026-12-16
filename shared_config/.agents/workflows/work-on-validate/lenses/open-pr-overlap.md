Does an open PR already do this work, or collide with it?

Work from `open_prs`. Read the diffs of any whose files intersect the paths the ticket
implicates (`gh pr diff <number>`). Distinguish three cases and say which applies: already
does the work, touches the same lines and would conflict, or merely nearby and harmless.

Check PR titles and branch names for the ticket key too. Somebody may already be on this.
