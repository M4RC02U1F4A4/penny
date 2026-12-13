package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #211: an older binary does not start on a database a newer one
// migrated: it says which versions it found and knows.
func TestOpenRefusesANewerDatabase(t *testing.T) {
	all, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	newest := all[len(all)-1].version
	path := filepath.Join(t.TempDir(), "penny.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, fmt.Sprintf(`INSERT INTO schema_migrations (version) VALUES (%d)`, newest+1))
	_ = s.Close()

	s, err = Open(context.Background(), path)
	if err == nil {
		_ = s.Close()
		t.Fatal("opened a database of a newer schema")
	}
	for _, want := range []string{fmt.Sprint(newest + 1), fmt.Sprint(newest)} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not name version %s", err, want)
		}
	}
}
