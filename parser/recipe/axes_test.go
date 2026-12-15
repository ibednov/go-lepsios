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
