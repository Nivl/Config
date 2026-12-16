// Package sync is the Claude Code entry point to the config sync. It
// runs the engine in internal/agents/sync over the legacy Claude
// target, and keeps the names its callers and tests already use.
package sync

import agentsync "github.com/Nivl/config/internal/agents/sync"

// Summary is what Sync returns. See agentsync.Summary.
type Summary = agentsync.Summary
