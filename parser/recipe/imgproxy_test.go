package recipe

import "testing"

func TestUnwrapImgproxySourceOnliner(t *testing.T) {
	in := "https://imgproxy.onliner.by/DdBlJi5AR1brd2t73iIiSgRMUAJZeg9QZNnMEh-fvYc/w:170/h:250/z:2/f:jpg/aHR0cHM6Ly9jb250/ZW50Lm9ubGluZXIu/YnkvY2F0YWxvZy9k/ZXZpY2UvMjAyNi85/YWEzZjU0OGVmZGEy/N2YwY2Y3OTQ1YjQ3/M2RhZDcwNS5qcGc"
	got := unwrapImgproxySource(in)
	if !stringsHasPrefix(got, "https://content.onliner.by/") {
		t.Fatalf("got %q", got)
	}
	if got == in {
		t.Fatal("unchanged")
	}
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
