module github.com/qrotux/wireleaf/reflector/compat

go 1.26

require (
	github.com/gofrs/uuid v4.4.0+incompatible
	github.com/gofrs/uuid/v5 v5.5.1
	github.com/google/uuid v1.6.0
	github.com/guregu/null v4.0.0+incompatible
	github.com/guregu/null/v5 v5.0.0
	github.com/guregu/null/v6 v6.0.0
	github.com/jackc/pgx/v5 v5.13.0
	github.com/qrotux/wireleaf v0.6.0
	github.com/qrotux/wireleaf/jsonshape v0.0.0-00010101000000-000000000000
	github.com/qrotux/wireleaf/reflector v0.6.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
	github.com/shopspring/decimal v1.6.0
	github.com/swaggest/jsonschema-go v0.3.79
	gopkg.in/guregu/null.v4 v4.0.0
	gorm.io/datatypes v1.2.7
	gorm.io/gorm v1.31.2
)

require (
	filippo.io/edwards25519 v1.1.0 // indirect
	github.com/go-sql-driver/mysql v1.8.1 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	github.com/swaggest/refl v1.4.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	gorm.io/driver/mysql v1.5.6 // indirect
)

// Test-only and never required by another module, so never tagged: it always
// builds against the sibling checkouts.
replace github.com/qrotux/wireleaf => ../..

replace github.com/qrotux/wireleaf/reflector => ..

replace github.com/qrotux/wireleaf/jsonshape => ../../jsonshape
