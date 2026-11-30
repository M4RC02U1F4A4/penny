package api

import (
	"sort"
	"strings"
	"testing"
)

// TestOpenAPIMatchesRoutes: every registered operation is documented and
// every documented operation is registered.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	doc, err := openAPIDocument()
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	paths, _ := doc["paths"].(map[string]any)
	for path, item := range paths {
		ops, _ := item.(map[string]any)
		for method := range ops {
			if method == "parameters" {
				continue
			}
			documented[strings.ToUpper(method)+" "+path] = true
		}
	}
	a := build(Options{})
	registered := map[string]bool{}
	for _, r := range a.routes {
		registered[r.Method+" "+r.Pattern] = true
	}
	var missing, extra []string
	for k := range registered {
		if !documented[k] {
			missing = append(missing, k)
		}
	}
	for k := range documented {
		if !registered[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("not documented: %v\ndocumented but not registered: %v", missing, extra)
	}
}
