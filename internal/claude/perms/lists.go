package perms

// ListName identifies one of the three permission lists. The string
// value is also the JSON key under `permissions`.
type ListName string

const (
	// ListAllow is the auto-approve list (`permissions.allow`).
	ListAllow ListName = "allow"
	// ListAsk is the prompt-each-time list (`permissions.ask`).
	ListAsk ListName = "ask"
	// ListDeny is the auto-reject list (`permissions.deny`).
	ListDeny ListName = "deny"
)

// AllLists returns the three lists in stable order. Callers use this
// when scanning across lists for cross-list conflicts.
func AllLists() []ListName {
	return []ListName{ListAllow, ListAsk, ListDeny}
}
