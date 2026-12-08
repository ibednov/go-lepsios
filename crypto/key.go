package crypto

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// ParseAES256Key accepts a 32-byte raw key, standard/URL-safe base64 of 32 bytes,
// or 64-char hex. Whitespace is trimmed. Used for env master keys that seal secrets at rest.
func ParseAES256Key(s string) ([]byte, error) {
	// Raw 32-byte keys may contain whitespace bytes; do not TrimSpace first.
	if len(s) == 32 {
		return []byte(s), nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("crypto: empty AES-256 key")
	}
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("crypto: AES-256 key must be 32 raw bytes, 64 hex chars, or base64 of 32 bytes")
}
