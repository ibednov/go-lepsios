package recipe

import (
	"strings"
	"testing"
)

func TestUnwrapImgproxySourceOnlinerKeepsImgproxy(t *testing.T) {
	in := "https://imgproxy.onliner.by/DdBlJi5AR1brd2t73iIiSgRMUAJZeg9QZNnMEh-fvYc/w:170/h:250/z:2/f:jpg/aHR0cHM6Ly9jb250/ZW50Lm9ubGluZXIu/YnkvY2F0YWxvZy9k/ZXZpY2UvMjAyNi85/YWEzZjU0OGVmZGEy/N2YwY2Y3OTQ1YjQ3/M2RhZDcwNS5qcGc"
	got := unwrapImgproxySource(in)
	if !strings.Contains(got, "imgproxy.onliner.by") {
		t.Fatalf("expected imgproxy host, got %q", got)
	}
	if !strings.Contains(got, "/w:800") || !strings.Contains(got, "/h:800") {
		t.Fatalf("expected enlarged w/h, got %q", got)
	}
	if strings.Contains(got, "content.onliner.by") {
		t.Fatalf("must not unwrap to content.onliner.by (403): %q", got)
	}
}

func TestUnwrapImgproxySourceNonOnlinerStillDecodes(t *testing.T) {
	// synthetic non-onliner imgproxy → source https://cdn.example/a.jpg
	src := "https://cdn.example/a.jpg"
	// base64url of src without padding, split like onliner
	enc := "aHR0cHM6Ly9jZG4uZXhhbXBsZS9hLmpwZw"
	in := "https://imgproxy.other.example/sig/w:10/h:10/f:jpg/" + enc[:10] + "/" + enc[10:]
	got := unwrapImgproxySource(in)
	if got != src {
		t.Fatalf("got %q want %q", got, src)
	}
}
