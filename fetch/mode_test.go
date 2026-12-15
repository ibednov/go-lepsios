package fetch

import "testing"

func TestNormalizeMode(t *testing.T) {
	if NormalizeMode("") != ModeHTTP || NormalizeMode(" Stealth ") != ModeStealth {
		t.Fatal("normalize")
	}
	if !ValidMode("dynamic") || ValidMode("warp") {
		t.Fatal("valid")
	}
	if NeedsRemote("http") || !NeedsRemote("stealth") || !NeedsRemote("browser") {
		t.Fatal("remote")
	}
}
