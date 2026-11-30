module github.com/ibednov/go-lepsios/crawler

go 1.25.0

require (
	github.com/ibednov/go-lepsios/productmatch v0.1.2
	github.com/shopspring/decimal v1.4.0
	golang.org/x/net v0.34.0
)

// sibling leaf — monorepo only; publish still tags crawler independently
replace github.com/ibednov/go-lepsios/productmatch => ../productmatch
