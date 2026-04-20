package util

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// NewID returns a compact, prefixed identifier suitable for rooms, characters, documents, and messages.
func NewID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return prefix + "_" + time.Now().UTC().Format("20060102150405.000000000")
	}

	return prefix + "_" + hex.EncodeToString(buf)
}
