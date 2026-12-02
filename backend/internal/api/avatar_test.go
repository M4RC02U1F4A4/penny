package api

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Issue #183: a user's own picture, stored, served and removed.
func TestAvatar(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	var me store.User
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, &me)
	if me.AvatarAt != nil {
		t.Fatalf("a picture before any: %v", *me.AvatarAt)
	}
	alice.wantProblem(http.MethodGet, "/me/avatar", nil, http.StatusNotFound, codeNotFound)

	pic := tinyPNG(t)
	alice.must(http.MethodPut, "/me/avatar", map[string]any{"image": base64.StdEncoding.EncodeToString(pic)}, http.StatusNoContent, nil)
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, &me)
	if me.AvatarAt == nil {
		t.Fatal("no avatar_at after the upload")
	}
	r := alice.do(http.MethodGet, "/me/avatar", nil)
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "image/png" || !bytes.Equal(r.body, pic) ||
		!strings.Contains(r.header.Get("Cache-Control"), "private") {
		t.Fatalf("%d %v %d bytes", r.status, r.header, len(r.body))
	}

	// Someone else sees only their own (none).
	bob := ts.register("bob")
	bob.wantProblem(http.MethodGet, "/me/avatar", nil, http.StatusNotFound, codeNotFound)

	// Not an image, or too big.
	alice.wantProblem(http.MethodPut, "/me/avatar", map[string]any{"image": base64.StdEncoding.EncodeToString([]byte("not a picture"))}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPut, "/me/avatar", map[string]any{"image": "%%%"}, http.StatusUnprocessableEntity, codeValidationFailed)
	big := append(append([]byte{}, pic...), make([]byte, 300<<10)...)
	alice.wantProblem(http.MethodPut, "/me/avatar", map[string]any{"image": base64.StdEncoding.EncodeToString(big)}, http.StatusUnprocessableEntity, codeValidationFailed)

	alice.must(http.MethodDelete, "/me/avatar", nil, http.StatusNoContent, nil)
	var after store.User
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, &after)
	if after.AvatarAt != nil {
		t.Fatal("avatar_at after the removal")
	}
	alice.wantProblem(http.MethodGet, "/me/avatar", nil, http.StatusNotFound, codeNotFound)
	alice.must(http.MethodDelete, "/me/avatar", nil, http.StatusNoContent, nil)
}
