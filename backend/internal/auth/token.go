package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// TokenPrefix marks an API token, so a leaked one is easy to recognise.
const TokenPrefix = "pny_"

func random43() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken is what is stored of a token or a session: SHA-256, hex. A slow
// hash is not needed for 256 random bits, and this runs on every request.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// NewAPIToken returns a token, its hash and the hint shown in lists
// ("pny_" + four characters + "…" + the last four).
func NewAPIToken() (plain, hash, hint string) {
	plain = TokenPrefix + random43()
	return plain, HashToken(plain), plain[:8] + "…" + plain[len(plain)-4:]
}

// NewSessionToken returns the value of a session cookie and its hash.
func NewSessionToken() (plain, hash string) {
	plain = random43()
	return plain, HashToken(plain)
}
