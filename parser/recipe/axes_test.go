package recipe

import "testing"

func TestEffectiveAxes(t *testing.T) {
	c := Config{Code: "x", Hosts: []string{"a.test"}, ProductLinkRegex: `https://a\.test/p/\d+`}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.EffectiveJob() != JobListing || c.EffectiveKind() != KindListing || c.EffectiveFetch() != "http" {
		t.Fatalf("job=%s kind=%s fetch=%s", c.EffectiveJob(), c.EffectiveKind(), c.EffectiveFetch())
	}
	c2 := Config{Code: "y", Hosts: []string{"b.test"}, Fetch: "stealth", Kind: KindAPI, APIURLTemplate: "https://api/{id}"}
	if c2.EffectiveJob() != JobCard || c2.EffectiveKind() != KindAPI || c2.EffectiveFetch() != "stealth" {
		t.Fatalf("%+v", c2)
	}
	bad := Config{Code: "z", Hosts: []string{"c.test"}, Fetch: "warp"}
	if bad.Validate() == nil {
		t.Fatal("want fetch validate error")
	}
}

func TestMergeKeepsBaseAxesWhenOverlayOmits(t *testing.T) {
	base := []Config{{
		Code: "wildberries", Hosts: []string{"wildberries.by"},
		Fetch: "stealth", Job: JobCard, Kind: KindAPI,
		APIURLTemplates: []string{"https://x/{id}"},
	}}
	extra := Config{
		Code: "wildberries", Hosts: []string{"wildberries.by", "wildberries.ru"},
		// no fetch/job/kind — old DB overlay shape
		APIURLTemplates: []string{"https://y/{id}"},
	}
	got := Merge(base, extra)
	if len(got) != 1 {
		t.Fatalf("len=%d", len(got))
	}
	c := got[0]
	if c.Fetch != "stealth" || c.Job != JobCard || c.Kind != KindAPI {
		t.Fatalf("axes wiped: fetch=%q job=%q kind=%q", c.Fetch, c.Job, c.Kind)
	}
	if len(c.APIURLTemplates) != 1 || c.APIURLTemplates[0] != "https://y/{id}" {
		t.Fatalf("templates: %#v", c.APIURLTemplates)
	}
	if len(c.Hosts) != 2 {
		t.Fatalf("hosts: %#v", c.Hosts)
	}
}
