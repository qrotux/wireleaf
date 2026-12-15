package reflector

var (
	ComponentConflictKeys = componentConflictKeys
	ComponentMetaKeys     = componentMetaKeys
	CloseObjectsPass      = closeObjects
	WalkComponents        = (*Reflector).walkComponents
	SanitiseGenericName   = sanitiseGenericName
)
