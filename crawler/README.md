# crawler

Catalog **crawlers**: Discover product refs, Fetch raw offers.

Not single-URL wishlist parse — see sibling leaf `parser`.
Crawlers may call `parser` when a product page needs shared extract (optional).

## API
- `Adapter` — `Discover` / `Fetch`
- `Registry.RegisterFactory(kind, …)`
- kinds: `woocommerce_store_api`, `tilda_store`, `sitemap_jsonld`
- `httpclient`, `errors`, `pricing`, `plan`, `resolve`
- `resolve.Match` — score sitemap/search candidates by identity (`sitemap_identity` | `search_template`); host fetches
- `resolve.BuildSearchURL` — fill `searchUrlTemplate` (`{query}` / `{q}` / `{sku}` / `{gtin}`)
- `politeness` — per-host limiter + jitter, circuit breaker, challenge backoff, UA pool, activity windows, `Interleave` by host, tier/`NextDueAt`

## Host owns
UA defaults, category filters, FX, matching, schedule, DB outcomes, writing `product_source_urls`, persisting host state.
