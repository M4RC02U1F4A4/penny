package exportdoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

// standard decodes as encoding/json does, unknown fields refused.
func standard(b []byte) (Document, error) {
	var d Document
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	err := dec.Decode(&d)
	return d, err
}

// Issue #209: Decode reads what encoding/json reads.
func TestDecodeMatchesEncodingJSON(t *testing.T) {
	demo, err := os.ReadFile(demoPath)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{
		"demo": demo,
		"nulls and empty lists": []byte(`{"format":"penny","version":1,"accounts":null,"categories":[],
			"budgets":[null,{"category_key":"spesa","amounts":null}],"splits":[{"parts":[{"amount":-100},null]}]}`),
		"budgets, splits, owed": []byte(`{"format":"penny","version":1,
			"budgets":[{"category_key":"spesa","period":"month","start":"2026-01-01","end":null,"carry":true,
				"amounts":[{"from":"2026-01-01","amount":40000,"reset_carry":false},{"from":"2026-06-01","amount":45000,"reset_carry":true}]}],
			"splits":[{"account_key":"conto","date":"2026-11-02","description":"Supermercato","merchant_key":null,"note":"","event_key":null,
				"parts":[{"category_key":"spesa","amount":-3000},{"category_key":null,"amount":-1250}]}],
			"owed":[{"expense_key":"t1","person":"bob","amount":1500}]}`),
		"keys in any case, repeated": []byte(`{"Format":"penny","VERSION":1,"Accounts":[{"KEY":"a"}],
			"merchants":[{"key":"m1"}],"merchants":[{"key":"m2"},{"key":"m3"}]}`),
	} {
		want, err := standard(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: decoded differently\n got %+v\nwant %+v", name, got, want)
		}
	}
}

func TestDecodeRefusals(t *testing.T) {
	for body, want := range map[string]error{
		``:                                    ErrNotObject,
		`[]`:                                  ErrNotObject,
		`nonsense`:                            ErrNotObject,
		`{}`:                                  ErrVersion,
		`{"format":"penny"}`:                  ErrVersion,
		`{"format":"cent","version":1}`:       ErrVersion,
		`{"version":2,"accounts":"nonsense"}`: ErrVersion,
	} {
		if _, err := Decode(strings.NewReader(body)); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", body, err, want)
		}
	}
	// The rest is JSON that is not a document.
	for _, body := range []string{
		`{"format":"penny","version":1,"colour":"blu"}`,
		`{"format":"penny","version":1,"accounts":[{"colour":"blu"}]}`,
		`{"format":"penny","version":1,"budgets":[{"colour":"blu"}]}`,
		`{"format":"penny","version":1,"accounts":5}`,
		`{"format":"penny","version":1,"budgets":[5]}`,
		`{"format":"penny","version":1,"accounts":[`,
		`{"format":"penny","version":1} {}`,
	} {
		_, err := Decode(strings.NewReader(body))
		if err == nil || errors.Is(err, ErrNotObject) || errors.Is(err, ErrVersion) {
			t.Errorf("%q: %v", body, err)
		}
	}
}

// errReader fails every read: Decode must not reach it.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read past the limit") }

// Issue #209: Decode stops at the first row past a list's limit and
// reads no further.
func TestDecodeStopsAtTheLimit(t *testing.T) {
	for path, lim := range listLimits {
		section, nested, _ := strings.Cut(path, ".")
		head, at, tail := `{"format":"penny","version":1,"`+section+`":[`, section, `]}`
		row := "{}"
		if nested != "" {
			head, at, tail = head+`{"`+nested+`":[`, section+"[0]."+nested, `]}]}`
			// A list of keys holds strings, not objects.
			st := reflect.TypeFor[Document]().Field(fieldsOf(reflect.TypeFor[Document]()).byName[section].index).Type.Elem()
			if st.Field(fieldsOf(st).byName[nested].index).Type.Elem().Kind() == reflect.String {
				row = `"k"`
			}
		}
		_, err := Decode(io.MultiReader(strings.NewReader(head+strings.Repeat(row+",", lim.max+1)), errReader{}))
		var le *LimitError
		if !errors.As(err, &le) || le.Path != at || le.Code != lim.code {
			t.Errorf("%s: %v, want %s %s", path, err, at, lim.code)
		}
		// At the limit, the list is read whole.
		body := head + strings.TrimSuffix(strings.Repeat(row+",", lim.max), ",") + tail
		if _, err := Decode(strings.NewReader(body)); err != nil {
			t.Errorf("%s at its limit: %v", path, err)
		}
	}
}

// listLimits has every list of a document, with Validate's bounds, paths
// and codes.
func TestListLimitsMatchValidate(t *testing.T) {
	var missing []string
	var lists func(typ reflect.Type, prefix string)
	lists = func(typ reflect.Type, prefix string) {
		for name, f := range fieldsOf(typ).byName {
			ft := typ.Field(f.index).Type
			if ft.Kind() != reflect.Slice {
				continue
			}
			path := join(prefix, name)
			if _, ok := listLimits[path]; !ok {
				missing = append(missing, path)
			}
			if ft.Elem().Kind() == reflect.Struct {
				lists(ft.Elem(), path)
			}
		}
	}
	lists(reflect.TypeFor[Document](), "")
	if len(missing) > 0 {
		t.Fatalf("lists without a limit in listLimits: %v", missing)
	}

	codeAt := func(d Document, path string) string {
		for _, p := range Validate(d) {
			if p.Path == path && (p.Code == "too_many" || p.Code == "invalid") {
				return p.Code
			}
		}
		return ""
	}
	for path, lim := range listLimits {
		section, nested, _ := strings.Cut(path, ".")
		for _, n := range []int{lim.max, lim.max + 1} {
			d := Document{Format: Format, Version: Version}
			sv := reflect.ValueOf(&d).Elem().Field(fieldsOf(reflect.TypeFor[Document]()).byName[section].index)
			at := section
			if nested == "" {
				sv.Set(reflect.MakeSlice(sv.Type(), n, n))
			} else {
				sv.Set(reflect.MakeSlice(sv.Type(), 1, 1))
				row := sv.Index(0)
				lv := row.Field(fieldsOf(row.Type()).byName[nested].index)
				lv.Set(reflect.MakeSlice(lv.Type(), n, n))
				at = section + "[0]." + nested
			}
			got, want := codeAt(d, at), ""
			if n > lim.max {
				want = lim.code
			}
			if got != want {
				t.Errorf("%s with %d rows: Validate says %q at %s, want %q", path, n, got, at, want)
			}
		}
	}
}
