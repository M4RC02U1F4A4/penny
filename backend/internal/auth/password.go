// Package auth makes and checks credentials: password hashes, API tokens and
// session tokens. It stores nothing.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters: 64 MiB, 3 passes, 2 lanes.
const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

var b64 = base64.RawStdEncoding

// maxArgonRuns bounds the argon2 runs going on at once (issue #208): each
// takes 64 MiB, so the bound is a fixed number, not the core count of a
// host whose container may have a slice of it. One at a time: with two, a
// burst of sign-ins sometimes kept a third block resident. Extra callers
// wait their turn in argonSlots, as long as their request lasts.
const maxArgonRuns = 1

var argonSlots = make(chan struct{}, maxArgonRuns)

// idKey is argon2.IDKey (tests watch it).
var idKey = argon2.IDKey

// argonKey runs idKey in one of the argonSlots, or gives up with the
// context's error when ctx ends first.
func argonKey(ctx context.Context, pw, salt []byte, t, m uint32, p uint8, keyLen uint32) ([]byte, error) {
	select {
	case argonSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-argonSlots }()
	key := idKey(pw, salt, t, m, p, keyLen)
	// The run's 64 MiB are garbage now. Left to the collector's pace, the
	// heap grows to twice the live runs before they are reused; collecting
	// the block before the slot is given back lets the next run take its
	// place. The worst case is still one live block and one freed but not
	// yet reused (issue #208).
	runtime.GC()
	return key, nil
}

// HashPassword returns the PHC string of an argon2id hash of pw.
func HashPassword(ctx context.Context, pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := argonKey(ctx, []byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

var errBadHash = errors.New("not an argon2id hash")

// VerifyPassword checks pw against a PHC string made by HashPassword (with
// whatever parameters it records).
func VerifyPassword(ctx context.Context, hash, pw string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 {
		return false, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errBadHash
	}
	got, err := argonKey(ctx, []byte(pw), salt, t, m, p, uint32(len(want)))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash is checked when the user does not exist, so a login takes as
// long for an unknown name as for a wrong password.
var dummyHash, _ = HashPassword(context.Background(), "penny-dummy-password")

// DummyVerify spends the time of one verification and returns false.
func DummyVerify(ctx context.Context, pw string) {
	_, _ = VerifyPassword(ctx, dummyHash, pw)
}
