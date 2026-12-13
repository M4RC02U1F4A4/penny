package api

import (
	"net/http"
	"runtime"
	"strings"
	"testing"
)

// emptyObjects is a JSON array of n empty objects: three bytes a row, each
// of which would become a whole struct.
func emptyObjects(n int) string {
	return "[" + strings.TrimSuffix(strings.Repeat("{},", n), ",") + "]"
}

// allocated is how many bytes f allocates, in the whole process.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func wantOnly(t *testing.T, p Problem, field, code string) {
	t.Helper()
	if len(p.Errors) != 1 || p.Errors[0].Field != field || p.Errors[0].Code != code {
		t.Fatalf("errors %+v, want only %s %s", p.Errors, field, code)
	}
}

// Issue #209: a batch of more than maxBatch items is refused with the same
// answer as before, while decoding, without building every item.
func TestBatchTooManyItemsIsRefusedEarly(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	for _, n := range []int{0, maxBatch + 1} {
		body := `{"items":` + emptyObjects(n) + `}`
		p := alice.wantProblem(http.MethodPost, "/transactions/batch", body, http.StatusUnprocessableEntity, codeValidationFailed)
		wantOnly(t, p, "items", "count")
	}
	// Unknown fields in an item are still refused as before.
	alice.wantProblem(http.MethodPost, "/transactions/batch", `{"items":[{"colour":"blu"}]}`, http.StatusBadRequest, codeInvalidRequest)
	alice.wantProblem(http.MethodPost, "/transactions/batch", `{"items":5}`, http.StatusBadRequest, codeInvalidRequest)

	const rows = 200_000 // 600 KB of body; built whole, about 100 MB of items
	body := `{"items":` + emptyObjects(rows) + `}`
	var p Problem
	got := allocated(func() {
		p = alice.wantProblem(http.MethodPost, "/transactions/batch", body, http.StatusUnprocessableEntity, codeValidationFailed)
	})
	wantOnly(t, p, "items", "count")
	t.Logf("refusing %d items allocated %d KiB", rows, got>>10)
	if got > 16<<20 {
		t.Fatalf("refusing %d items allocated %d MiB", rows, got>>20)
	}
}
