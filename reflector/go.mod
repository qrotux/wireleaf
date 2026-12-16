module github.com/qrotux/wireleaf/reflector

go 1.26

require (
	github.com/qrotux/wireleaf v0.8.0
	github.com/qrotux/wireleaf/jsonshape v0.8.0
)

// Dev-time override: inside this repo the reflector always builds against the
// sibling core checkout. Consumers resolve the version above (or pin
// their own commit with a replace of github.com/qrotux/wireleaf).
replace github.com/qrotux/wireleaf => ../

replace github.com/qrotux/wireleaf/jsonshape => ../jsonshape
