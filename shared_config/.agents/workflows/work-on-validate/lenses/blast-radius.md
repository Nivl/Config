If the code this ticket implicates changes, what else is affected?

Find the callers. Find the tests that cover it. Find the config, feature flags, migrations,
scheduled jobs, and consumers downstream. Name each one with a path.

Report the side effects the ticket does not mention. Those are the ones that turn a small fix
into an incident, and the ticket author is the person least likely to have listed them.
