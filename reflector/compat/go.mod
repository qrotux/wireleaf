module github.com/qrotux/wireleaf/reflector/compat

go 1.26

require (
	github.com/google/uuid v1.6.0
	github.com/qrotux/wireleaf v0.6.0
	github.com/qrotux/wireleaf/reflector v0.6.0
	github.com/swaggest/jsonschema-go v0.3.79
)

require (
	github.com/qrotux/wireleaf/jsonshape v0.0.0-00010101000000-000000000000 // indirect
	github.com/swaggest/refl v1.4.0 // indirect
)

// Test-only and never required by another module, so never tagged: it always
// builds against the sibling checkouts.
replace github.com/qrotux/wireleaf => ../..

replace github.com/qrotux/wireleaf/reflector => ..

replace github.com/qrotux/wireleaf/jsonshape => ../../jsonshape
