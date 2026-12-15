module github.com/qrotux/wireleaf/apidoc/crosscheck

go 1.26

require (
	github.com/qrotux/wireleaf v0.6.0
	github.com/qrotux/wireleaf/reflector v0.6.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
)

require (
	github.com/qrotux/wireleaf/jsonshape v0.0.0-00010101000000-000000000000 // indirect
	github.com/swaggest/jsonschema-go v0.3.79 // indirect
	github.com/swaggest/refl v1.4.0 // indirect
	golang.org/x/text v0.40.0 // indirect
)

// Dev-time override: this module is test-only and always builds against the
// sibling core checkout. Consumers resolve the version above (or pin
// their own commit with a replace of github.com/qrotux/wireleaf).
replace github.com/qrotux/wireleaf => ../..

// Tests drive the real reflector; production code of this module does not
// import it.
replace github.com/qrotux/wireleaf/reflector => ../../reflector

replace github.com/qrotux/wireleaf/jsonshape => ../../jsonshape
