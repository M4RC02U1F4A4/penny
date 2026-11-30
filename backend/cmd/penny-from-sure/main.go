// Command penny-from-sure converts a Sure export (the ZIP of "Export data",
// or its all.ndjson) into a Penny export document, to load with
// POST /api/v1/import (or Impostazioni › Importa ed esporta) into an empty
// user.
//
// It works offline, prints only counts, and refuses to write its output
// inside a git working tree: the result is someone's financial history.
//
//	penny-from-sure -in sure-export.zip -out penny-export.json
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/sure"
)

func main() {
	in := flag.String("in", "", "the Sure export: ZIP or all.ndjson")
	out := flag.String("out", "", "where to write the Penny document (outside any git repository)")
	skipForeign := flag.Bool("skip-foreign", false, "leave out rows in a currency other than the euro instead of stopping")
	flag.Parse()
	if *in == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*in, *out, *skipForeign); err != nil {
		fmt.Fprintln(os.Stderr, "penny-from-sure:", err)
		os.Exit(1)
	}
}

// insideGit reports whether path lies in a git working tree.
func insideGit(path string) bool {
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return true
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func run(in, out string, skipForeign bool) error {
	if insideGit(out) {
		return errors.New("the output is inside a git repository: write it somewhere else")
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	doc, rep, err := sure.Convert(data, sure.Options{SkipForeign: skipForeign, Today: civil.Today(time.Local, time.Now())})
	if err != nil {
		return err
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, b, 0o600); err != nil {
		return err
	}
	fmt.Printf("accounts %d, categories %d, merchants %d, transactions %d, transfers %d, valuations %d\n",
		rep.Accounts, rep.Categories, rep.Merchants, rep.Transactions, rep.Transfers, rep.Valuations)
	reasons := make([]string, 0, len(rep.Skipped))
	for r := range rep.Skipped {
		reasons = append(reasons, r)
	}
	sort.Strings(reasons)
	for _, r := range reasons {
		fmt.Printf("left out: %d %s\n", rep.Skipped[r], r)
	}
	return nil
}
