package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	ctx := t.Context()
	h, err := HashPassword(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(ctx, h, "correct horse battery")
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
}

func TestWrongPassword(t *testing.T) {
	ctx := t.Context()
	h, _ := HashPassword(ctx, "correct horse battery")
	if ok, _ := VerifyPassword(ctx, h, "correct horse batterY"); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestHashIsPHC(t *testing.T) {
	ctx := t.Context()
	h, _ := HashPassword(ctx, "correct horse battery")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("hash %q", h)
	}
	h2, _ := HashPassword(ctx, "correct horse battery")
	if h == h2 {
		t.Fatal("same salt twice")
	}
}

func TestVerifyRejectsGarbage(t *testing.T) {
	ctx := t.Context()
	for _, h := range []string{"", "x", "$argon2id$v=19$m=65536,t=3,p=2$!!$!!", "$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA"} {
		if ok, err := VerifyPassword(ctx, h, "pw"); ok || err == nil {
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

// Issues #81 and #208: one argon2 run at a time, whatever the core count,
// since each takes 64 MiB.
func TestArgonRunsAreBounded(t *testing.T) {
	ctx := t.Context()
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
	h, err := HashPassword(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			if i%2 == 0 {
				_, _ = VerifyPassword(ctx, h, "correct horse battery")
			} else {
				_, _ = HashPassword(ctx, "correct horse battery")
			}
		})
	}
	wg.Wait()
	if most > maxArgonRuns || maxArgonRuns != 1 {
		t.Fatalf("%d argon2 runs at once, bound %d, want one at a time", most, maxArgonRuns)
	}
}

// Issue #208: a caller waiting for a slot leaves when its request is gone.
func TestArgonWaitEndsWithContext(t *testing.T) {
	real := idKey
	t.Cleanup(func() { idKey = real })
	started, release := make(chan struct{}), make(chan struct{})
	idKey = func(pw, salt []byte, _, _ uint32, _ uint8, keyLen uint32) []byte {
		started <- struct{}{}
		<-release
		return real(pw, salt, 1, 8, 1, keyLen)
	}
	var busy sync.WaitGroup
	for range maxArgonRuns {
		busy.Go(func() { _, _ = HashPassword(context.Background(), "correct horse battery") })
		<-started
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := VerifyPassword(ctx, dummyHash, "correct horse battery")
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter did not leave when its context ended")
	}
	close(release)
	busy.Wait()
}

func TestSessionToken(t *testing.T) {
	plain, hash := NewSessionToken()
	if len(plain) != 43 || HashToken(plain) != hash || strings.HasPrefix(plain, TokenPrefix) {
		t.Fatalf("session %q", plain)
	}
}
