module github.com/ibednov/go-lepsios/browser

go 1.25.0

require (
	github.com/ibednov/go-lepsios/fetch v0.0.0
	github.com/mxschmitt/playwright-go v0.6201.1
)

require (
	github.com/deckarep/golang-set/v2 v2.8.0 // indirect
	github.com/go-stack/stack v1.8.1 // indirect
	github.com/stretchr/testify v1.11.1 // indirect
)

// sibling leaf — monorepo only; publish still tags browser independently
replace github.com/ibednov/go-lepsios/fetch => ../fetch
