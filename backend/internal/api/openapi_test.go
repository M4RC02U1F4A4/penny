package api

import (
	"os"
	"path/filepath"
	"regexp"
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

// TestOperationsAreDescribed: every operation has a summary and responses,
// and every request body has a schema and an example.
func TestOperationsAreDescribed(t *testing.T) {
	doc, err := openAPIDocument()
	if err != nil {
		t.Fatal(err)
	}
	for path, item := range doc["paths"].(map[string]any) {
		for method, raw := range item.(map[string]any) {
			if method == "parameters" {
				continue
			}
			op := raw.(map[string]any)
			name := strings.ToUpper(method) + " " + path
			if s, _ := op["summary"].(string); s == "" {
				t.Errorf("%s: no summary", name)
			}
			if rs, _ := op["responses"].(map[string]any); len(rs) == 0 {
				t.Errorf("%s: no responses", name)
			}
			if body, ok := op["requestBody"].(map[string]any); ok {
				media := body["content"].(map[string]any)["application/json"].(map[string]any)
				if media["schema"] == nil {
					t.Errorf("%s: request body without schema", name)
				}
				if media["example"] == nil && !strings.Contains(path, "import") {
					t.Errorf("%s: request body without example", name)
				}
			}
		}
	}
}

// TestErrorCodesDocumented: every error code the code can answer with is in
// the Problem schema's enum, and every code of a refused field is there or
// in FieldCode's.
func TestErrorCodesDocumented(t *testing.T) {
	doc, err := openAPIDocument()
	if err != nil {
		t.Fatal(err)
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	enumOf := func(schema map[string]any, into map[string]bool) {
		for _, c := range schema["enum"].([]any) {
			into[c.(string)] = true
		}
	}
	problemCodes := map[string]bool{}
	enumOf(schemas["Problem"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any), problemCodes)
	fieldCodes := map[string]bool{}
	enumOf(schemas["FieldCode"].(map[string]any), fieldCodes)
	for c := range problemCodes {
		fieldCodes[c] = true // the data's refusals of a batch line or an import row
	}

	// The codes of a whole response: constants, conflicts, the store's
	// invalid input, problems.
	problemPatterns := []*regexp.Regexp{
		regexp.MustCompile(`code\w*\s+= "([a-z_]+)"`),
		regexp.MustCompile(`conflict\("([a-z_]+)"`),
		regexp.MustCompile(`invalid\([^,()]+, "([a-z_]+)"`),
		regexp.MustCompile(`problem\(http\.\w+, "([a-z_]+)"`),
	}
	// The codes of one field, whatever the field's name is (a literal or a
	// variable): the API's field(), the store's invalid() and the fee check
	// that passes its code on, the export document's checks.
	fieldPatterns := []*regexp.Regexp{
		regexp.MustCompile(`field\([^,()]+, "([a-z_]+)"\)`),
		regexp.MustCompile(`invalid\([^,()]+, "([a-z_]+)"`),
		regexp.MustCompile(`sideOf\([^,]+, "[a-z_]+", "([a-z_]+)"\)`),
		regexp.MustCompile(`bad\([^,]+, "([a-z_]+)"`),
	}
	var missing []string
	check := func(dirs []string, patterns []*regexp.Regexp, known map[string]bool, what string) {
		for _, dir := range dirs {
			files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
			for _, f := range files {
				if strings.HasSuffix(f, "_test.go") {
					continue
				}
				src, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				for _, re := range patterns {
					for _, m := range re.FindAllStringSubmatch(string(src), -1) {
						if !known[m[1]] {
							missing = append(missing, what+": "+f+": "+m[1])
						}
					}
				}
			}
		}
	}
	check([]string{".", "../store"}, problemPatterns, problemCodes, "Problem")
	check([]string{".", "../store", "../exportdoc"}, fieldPatterns, fieldCodes, "FieldCode")
	if len(missing) > 0 {
		t.Fatalf("codes not documented: %v", missing)
	}
}
