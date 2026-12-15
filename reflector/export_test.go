package reflector

var (
	ComponentConflictKeys = componentConflictKeys
	ComponentMetaKeys     = componentMetaKeys
	CloseObjectsPass      = closeObjects
	SanitiseGenericName   = sanitiseGenericName
	UUIDStringType        = uuidStringType
	DateStringType        = dateStringType
)

// DialectKeys lists the scalar keys of the walker's tag dialect, in order.
func DialectKeys() []string {
	out := make([]string, len(dialectKeys))
	for i, d := range dialectKeys {
		out[i] = d.key
	}
	return out
}
