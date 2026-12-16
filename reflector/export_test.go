package reflector

var (
	ComponentConflictKeys = componentConflictKeys
	ComponentMetaKeys     = componentMetaKeys
	CloseObjectsPass      = closeObjects
	SanitiseGenericName   = sanitiseGenericName
	UUIDStringType        = uuidStringType
	DateStringType        = dateStringType
	RootKey               = rootKey
)

// DialectKeys lists the scalar keys of the walker's tag dialect, in order.
func DialectKeys() []string {
	out := make([]string, len(dialectKeys))
	for i, d := range dialectKeys {
		out[i] = d.key
	}
	return out
}

// AddTableRow adds a built-in row for key, PkgPath()+"."+Name(), until the
// test ends; the table is package state, so its test must not run in parallel.
func AddTableRow(t interface{ Cleanup(func()) }, key string, s Substitute) {
	prev, had := table[key]
	table[key] = s
	t.Cleanup(func() {
		if had {
			table[key] = prev
		} else {
			delete(table, key)
		}
	})
}

// DisableRootSort walks the roots in the caller's order until the test ends;
// the switch is package state, so its test must not run in parallel.
func DisableRootSort(t interface{ Cleanup(func()) }) {
	prev := sortRoots
	sortRoots = false
	t.Cleanup(func() { sortRoots = prev })
}
