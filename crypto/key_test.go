package crypto

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestParseAES256Key(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	cases := []string{
		string(raw),
		hex.EncodeToString(raw),
		base64.StdEncoding.EncodeToString(raw),
		base64.RawURLEncoding.EncodeToString(raw),
	}
	for _, c := range cases {
		got, err := ParseAES256Key(c)
		if err != nil {
			t.Fatalf("ParseAES256Key(%q): %v", c, err)
		}
		if len(got) != 32 {
			t.Fatalf("len=%d", len(got))
		}
		for i := range raw {
			if got[i] != raw[i] {
				t.Fatalf("mismatch at %d", i)
			}
		}
	}
	if _, err := ParseAES256Key(""); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParseAES256Key("short"); err == nil {
		t.Fatal("expected error")
	}
}
