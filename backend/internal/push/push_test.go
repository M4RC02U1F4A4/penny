package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func unb64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The example of RFC 8291, section 5 and appendix A.
func TestEncryptMatchesRFC8291(t *testing.T) {
	asPriv, err := ecdh.P256().NewPrivateKey(unb64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	uaPublic := unb64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), uaPublic, unb64(t, "BTBZMqHH6r4Tts7J_aSIgg"), asPriv, unb64(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := unb64(t, "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml"+
		"mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT"+
		"pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN")
	if !bytes.Equal(got, want) {
		t.Fatalf("got  %s\nwant %s", base64.RawURLEncoding.EncodeToString(got), base64.RawURLEncoding.EncodeToString(want))
	}
}

// The VAPID token is an ES256 JWT for the push service's origin, signed
// with the key whose public half goes in k= (RFC 8292).
func TestVAPIDHeader(t *testing.T) {
	keys, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseKeys(keys.Private())
	if err != nil || again.Public() != keys.Public() {
		t.Fatalf("keys do not round-trip: %v", err)
	}
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	h, err := keys.authorization("https://fcm.googleapis.com/fcm/send/abc", "https://penny.example.org", now)
	if err != nil {
		t.Fatal(err)
	}
	var tok, k string
	for _, part := range strings.Split(strings.TrimPrefix(h, "vapid "), ", ") {
		if v, ok := strings.CutPrefix(part, "t="); ok {
			tok = v
		}
		if v, ok := strings.CutPrefix(part, "k="); ok {
			k = v
		}
	}
	if k != keys.Public() {
		t.Fatalf("k=%s", k)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q", tok)
	}
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(unb64(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Aud != "https://fcm.googleapis.com" || claims.Sub != "https://penny.example.org" || claims.Exp != now.Add(12*time.Hour).Unix() {
		t.Fatalf("claims %+v", claims)
	}
	pub := unb64(t, k)
	x, y := elliptic.Unmarshal(elliptic.P256(), pub) //nolint:staticcheck // only to build a verifying key
	sig := unb64(t, parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("signature does not verify")
	}
}

// A message goes to the endpoint encrypted for the subscription; a push
// service that answers 404 or 410 says the subscription is gone.
func TestSend(t *testing.T) {
	ua, err := ecdh.P256().GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	auth := []byte("0123456789abcdef")
	var got []byte
	var hdr http.Header
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		hdr = r.Header
		w.WriteHeader(status)
	}))
	defer srv.Close()
	keys, _ := NewKeys()
	s := &Sender{Keys: keys, Client: srv.Client(), Now: time.Now}
	sub := Subscription{Endpoint: srv.URL + "/push/1", P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()),
		Auth: base64.RawURLEncoding.EncodeToString(auth), Origin: "https://penny.example.org"}
	gone, err := s.Send(context.Background(), sub, []byte(`{"title":"Da confermare: Stipendio"}`))
	if err != nil || gone {
		t.Fatalf("send: gone %v, %v", gone, err)
	}
	if hdr.Get("Content-Encoding") != "aes128gcm" || hdr.Get("TTL") == "" || !strings.HasPrefix(hdr.Get("Authorization"), "vapid t=") {
		t.Fatalf("headers %v", hdr)
	}
	plain, err := decrypt(got, ua, auth)
	if err != nil || string(plain) != `{"title":"Da confermare: Stipendio"}` {
		t.Fatalf("decrypted %q, %v", plain, err)
	}
	status = http.StatusGone
	if gone, err := s.Send(context.Background(), sub, []byte("x")); !gone || err != nil {
		t.Fatalf("410: gone %v, %v", gone, err)
	}
}

func TestEndpointAllowed(t *testing.T) {
	for _, c := range []struct {
		url string
		ok  bool
	}{
		{"https://fcm.googleapis.com/fcm/send/abc", true},
		{"https://updates.push.services.mozilla.com/wpush/v2/abc", true},
		{"https://web.push.apple.com/abc", true},
		{"https://wns2-db5p.notify.windows.com/w/?token=abc", true},
		{"http://fcm.googleapis.com/fcm/send/abc", false},
		{"https://192.168.1.10/push", false},
		{"https://evil.example.org/fcm.googleapis.com", false},
		{"https://fcm.googleapis.com.evil.example.org/x", false},
		{"https://storage.googleapis.com/bucket/x", false},
		{"https://googleapis.com/x", false},
	} {
		if got := EndpointAllowed(c.url); got != c.ok {
			t.Errorf("%s: %v", c.url, got)
		}
	}
}

// A push service never redirects: the client does not follow one, so the
// server cannot be sent anywhere else.
func TestSendDoesNotFollowRedirects(t *testing.T) {
	followed := false
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }))
	defer target.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	ua, _ := ecdh.P256().GenerateKey(nil)
	keys, _ := NewKeys()
	client := NewClient()
	client.Transport = srv.Client().Transport
	s := &Sender{Keys: keys, Client: client, Now: time.Now}
	sub := Subscription{Endpoint: srv.URL + "/push/1", P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()),
		Auth: base64.RawURLEncoding.EncodeToString(make([]byte, 16)), Origin: "https://penny.example.org"}
	if _, err := s.Send(context.Background(), sub, []byte("x")); err == nil || followed {
		t.Fatalf("redirect followed %v, err %v", followed, err)
	}
}

// Issue #210: an endpoint is a capability URL; a failed send names its
// host, never its path or query.
func TestSendErrorHidesTheEndpointPath(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	host := srv.Listener.Addr().String()
	client := srv.Client()
	srv.Close() // nothing answers there any more
	ua, _ := ecdh.P256().GenerateKey(nil)
	keys, _ := NewKeys()
	s := &Sender{Keys: keys, Client: client, Now: time.Now}
	sub := Subscription{Endpoint: "https://" + host + "/push/secret-device-token?k=secret-query", P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()),
		Auth: base64.RawURLEncoding.EncodeToString(make([]byte, 16)), Origin: "https://penny.example.org"}
	_, err := s.Send(context.Background(), sub, []byte("x"))
	if err == nil {
		t.Fatal("sent to a closed server")
	}
	if msg := err.Error(); strings.Contains(msg, "secret") || !strings.Contains(msg, host) {
		t.Fatalf("error %q", msg)
	}
}
