// Package push sends Web Push messages (issue #156) with nothing but the
// standard library: the payload encrypted for the subscription (RFC 8291,
// aes128gcm) and the request signed with the server's VAPID key (RFC 8292).
// The push service carries the message but cannot read it.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Keys is the server's VAPID key pair: it signs every request, and browsers
// accept messages only from the key a subscription was made with.
type Keys struct {
	priv *ecdsa.PrivateKey
}

// NewKeys makes a new key pair.
func NewKeys() (*Keys, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Keys{priv: priv}, nil
}

// ParseKeys reads a key pair saved with Private.
func ParseKeys(private string) (*Keys, error) {
	raw, err := b64.DecodeString(private)
	if err != nil {
		return nil, err
	}
	priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, err
	}
	return &Keys{priv: priv}, nil
}

// Private is the private key as base64url, to keep in the database.
func (k *Keys) Private() string {
	raw, _ := k.priv.Bytes()
	return b64.EncodeToString(raw)
}

// Public is the public key as base64url (uncompressed point): the
// applicationServerKey a browser subscribes with.
func (k *Keys) Public() string {
	raw, _ := k.priv.PublicKey.Bytes()
	return b64.EncodeToString(raw)
}

// authorization is the Authorization header for a request to endpoint: an
// ES256 JWT for the endpoint's origin, valid 12 hours, naming sub (the
// installation's own URL) as the contact.
func (k *Keys) authorization(endpoint, sub string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	header := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": sub})
	if err != nil {
		return "", err
	}
	unsigned := header + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return fmt.Sprintf("vapid t=%s.%s, k=%s", unsigned, b64.EncodeToString(sig), k.Public()), nil
}

// recordSize is the one record a message fits in.
const recordSize = 4096

// encrypt is RFC 8291: plaintext for the user agent's key and secret, with
// an ephemeral server key and a salt, as one aes128gcm record with its
// header.
func encrypt(plaintext, uaPublic, authSecret []byte, asPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, err
	}
	secret, err := asPriv.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic := asPriv.PublicKey().Bytes()
	prkKey, err := hkdf.Extract(sha256.New, secret, authSecret)
	if err != nil {
		return nil, err
	}
	ikm, err := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(uaPublic)+string(asPublic), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(plaintext)+1+gcm.Overhead() > recordSize {
		return nil, errors.New("push: message too long")
	}
	header := make([]byte, 0, 16+4+1+len(asPublic))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, byte(len(asPublic)))
	header = append(header, asPublic...)
	return gcm.Seal(header, nonce, append(append([]byte{}, plaintext...), 0x02), nil), nil
}

// Subscription is where a browser receives messages: its push service URL
// and the keys it encrypts with, and the installation's own URL it was made
// from (the VAPID contact).
type Subscription struct {
	Endpoint string
	P256dh   string
	Auth     string
	Origin   string
}

// Sender sends messages.
type Sender struct {
	Keys   *Keys
	Client *http.Client
	Now    func() time.Time
}

// Send delivers one message. gone is true when the push service says the
// subscription no longer exists (404, 410): it should be forgotten.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte) (gone bool, err error) {
	uaPublic, err := b64.DecodeString(sub.P256dh)
	if err != nil {
		return false, err
	}
	auth, err := b64.DecodeString(sub.Auth)
	if err != nil {
		return false, err
	}
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return false, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return false, err
	}
	body, err := encrypt(payload, uaPublic, auth, eph, salt)
	if err != nil {
		return false, err
	}
	authz, err := s.Keys.authorization(sub.Endpoint, sub.Origin, s.Now())
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", authz)
	res, err := s.Client.Do(req)
	if err != nil {
		// The endpoint is a capability URL: the error names its host
		// only, never its path or query (issue #210).
		var ue *url.Error
		if errors.As(err, &ue) {
			err = fmt.Errorf("%s %s: %w", ue.Op, req.URL.Host, ue.Err)
		}
		return false, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return true, nil
	case res.StatusCode >= 300:
		return false, fmt.Errorf("push service answered %d", res.StatusCode)
	}
	return false, nil
}

// pushHosts are the push services of the browsers Penny runs in: Google's
// host exactly, the others with their subdomains. The server sends only
// there, so a subscription cannot make it call anything else.
var (
	pushHosts    = []string{"fcm.googleapis.com"}
	pushSuffixes = []string{"push.services.mozilla.com", "push.apple.com", "notify.windows.com"}
)

// NewClient is the HTTP client to send with: a push service answers, it
// never redirects, so a redirect is not followed (it would let a push host
// send the server elsewhere).
func NewClient() *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// EndpointAllowed says whether an endpoint is an https URL of a known push
// service.
func EndpointAllowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range pushHosts {
		if host == h {
			return true
		}
	}
	for _, h := range pushSuffixes {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}
