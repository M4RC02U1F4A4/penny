package auth

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(h, "correct horse battery")
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
}

func TestWrongPassword(t *testing.T) {
	h, _ := HashPassword("correct horse battery")
	if ok, _ := VerifyPassword(h, "correct horse batterY"); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestHashIsPHC(t *testing.T) {
	h, _ := HashPassword("correct horse battery")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("hash %q", h)
	}
	h2, _ := HashPassword("correct horse battery")
	if h == h2 {
		t.Fatal("same salt twice")
	}
}

func TestVerifyRejectsGarbage(t *testing.T) {
	for _, h := range []string{"", "x", "$argon2id$v=19$m=65536,t=3,p=2$!!$!!", "$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA"} {
		if ok, err := VerifyPassword(h, "pw"); ok || err == nil {
			t.Errorf("%q: %v %v", h, ok, err)
		}
	}
}

func TestAPITokenShape(t *testing.T) {
	plain, hash, hint := NewAPIToken()
	if !strings.HasPrefix(plain, "pny_") || len(plain) != 47 {
		t.Fatalf("token %q (%d)", plain, len(plain))
	}
	if hash != HashToken(plain) || len(hash) != 64 {
		t.Fatalf("hash %q", hash)
	}
	want := plain[:8] + "…" + plain[len(plain)-4:]
	if hint != want {
		t.Fatalf("hint %q, want %q", hint, want)
	}
	other, _, _ := NewAPIToken()
	if other == plain {
		t.Fatal("two equal tokens")
	}
}

// Issue #81: at most one argon2 run per CPU at a time.
func TestArgonRunsAreBounded(t *testing.T) {
	var mu sync.Mutex
	running, most := 0, 0
	real := idKey
	t.Cleanup(func() { idKey = real })
	idKey = func(pw, salt []byte, _, _ uint32, _ uint8, keyLen uint32) []byte {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		defer func() { mu.Lock(); running--; mu.Unlock() }()
		time.Sleep(5 * time.Millisecond) // a run takes a while: the others pile up
		return real(pw, salt, 1, 8, 1, keyLen)
	}
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 8 * runtime.NumCPU() {
		wg.Go(func() {
			if i%2 == 0 {
				_, _ = VerifyPassword(h, "correct horse battery")
			} else {
				_, _ = HashPassword("correct horse battery")
			}
		})
	}
	wg.Wait()
	if most > runtime.NumCPU() {
		t.Fatalf("%d argon2 runs at once on %d CPUs", most, runtime.NumCPU())
	}
}

func TestSessionToken(t *testing.T) {
	plain, hash := NewSessionToken()
	if len(plain) != 43 || HashToken(plain) != hash || strings.HasPrefix(plain, TokenPrefix) {
		t.Fatalf("session %q", plain)
	}
}
