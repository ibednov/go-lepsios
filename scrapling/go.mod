module github.com/ibednov/go-lepsios/scrapling

go 1.25.0

require github.com/ibednov/go-lepsios/fetch v0.0.0

// sibling leaf — monorepo only; publish still tags scrapling independently
replace github.com/ibednov/go-lepsios/fetch => ../fetch
