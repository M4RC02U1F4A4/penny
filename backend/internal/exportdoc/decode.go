package exportdoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"

	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// ErrNotObject is a body that does not start as a JSON object.
var ErrNotObject = errors.New("the body is not a JSON object")

// ErrVersion is a document of another format or version than this
// server reads.
var ErrVersion = errors.New("not a penny document of version 1")

// LimitError is a list of the document longer than it may be, at the path
// and with the code Validate gives it.
type LimitError struct{ Problem }

func (e *LimitError) Error() string { return e.Path + ": " + e.Code }

type listLimit struct {
	max  int
	code string
}

// listLimits are the longest lists a document may carry, by path without
// the indexes: the same bounds, paths and codes as Validate's.
var listLimits = map[string]listLimit{
	"accounts":           {limits.Accounts, "too_many"},
	"categories":         {limits.Categories, "too_many"},
	"merchants":          {limits.Merchants, "too_many"},
	"valuations":         {limits.Valuations, "too_many"},
	"transactions":       {limits.Transactions, "too_many"},
	"transfers":          {limits.Transfers, "too_many"},
	"series":             {limits.Series, "too_many"},
	"occurrences":        {limits.Occurrences, "too_many"},
	"budgets":            {limits.Budgets, "too_many"},
	"events":             {limits.Events, "too_many"},
	"splits":             {limits.Transactions, "too_many"},
	"owed":               {limits.Transactions, "too_many"},
	"goals":              {limits.Goals, "too_many"},
	"goals.moves":        {limits.GoalMoves, "too_many"},
	"goals.account_keys": {limits.Accounts, "too_many"},
	"budgets.amounts":    {limits.BudgetAmounts, "invalid"},
	"splits.parts":       {limits.SplitParts, "invalid"},
}

// Decode reads one document from r as encoding/json would, unknown fields
// refused, but list by list and row by row: it stops at the first list
// longer than its limit, before building the rest of it, and at a format
// or version it does not read, as soon as it has seen it (issue #209).
// A failed read of r is returned as it is.
func Decode(r io.Reader) (Document, error) {
	var d Document
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		if err == nil || err == io.EOF {
			return d, ErrNotObject
		}
		return d, fmt.Errorf("%w: %w", ErrNotObject, err)
	}
	var sawFormat, sawVersion bool
	err := object(dec, reflect.ValueOf(&d).Elem(), "", "", func(name string) error {
		switch name {
		case "format":
			sawFormat = true
			if d.Format != Format {
				return ErrVersion
			}
		case "version":
			sawVersion = true
			if d.Version != Version {
				return ErrVersion
			}
		}
		return nil
	})
	if err != nil {
		return d, err
	}
	if !sawFormat || !sawVersion {
		return d, ErrVersion
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			err = errors.New("unexpected data after the document")
		}
		return d, err
	}
	return d, nil
}

// object decodes the members of a JSON object, its '{' already read, into
// the struct v. path is v's place in the document for messages ("" at the
// top, "budgets[3]"), kind its place in listLimits ("", "budgets"). done,
// when not nil, is called after each member.
func object(dec *json.Decoder, v reflect.Value, path, kind string, done func(name string) error) error {
	fields := fieldsOf(v.Type())
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := tok.(string)
		f, ok := fields.byName[key]
		if !ok {
			for name, g := range fields.byName {
				if strings.EqualFold(name, key) {
					f, ok = g, true
					break
				}
			}
		}
		if !ok {
			return fmt.Errorf("json: unknown field %q", key)
		}
		fv := v.Field(f.index)
		listKind := join(kind, f.name)
		if lim, limited := listLimits[listKind]; limited {
			err = list(dec, fv, join(path, f.name), listKind, lim)
		} else {
			err = dec.Decode(fv.Addr().Interface())
		}
		if err != nil {
			return err
		}
		if done != nil {
			if err := done(f.name); err != nil {
				return err
			}
		}
	}
	_, err := dec.Token() // '}'
	return err
}

// list decodes a JSON array into the slice v, one element at a time, and
// stops at the first element past lim.
func list(dec *json.Decoder, v reflect.Value, path, kind string, lim listLimit) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		v.SetZero()
		return nil
	}
	if tok != json.Delim('[') {
		return fmt.Errorf("json: %s is not an array", path)
	}
	elem := v.Type().Elem()
	nested := hasLimitedList(kind)
	v.Set(reflect.MakeSlice(v.Type(), 0, 0))
	for i := 0; dec.More(); i++ {
		if i == lim.max {
			return &LimitError{Problem{Path: path, Code: lim.code}}
		}
		e := reflect.New(elem).Elem()
		if nested {
			if err := element(dec, e, fmt.Sprintf("%s[%d]", path, i), kind); err != nil {
				return err
			}
		} else if err := dec.Decode(e.Addr().Interface()); err != nil {
			return err
		}
		v.Set(reflect.Append(v, e))
	}
	_, err = dec.Token() // ']'
	return err
}

// element decodes one row that holds lists of its own: null leaves it
// zero, as encoding/json does.
func element(dec *json.Decoder, v reflect.Value, path, kind string) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch tok {
	case nil:
		return nil
	case json.Delim('{'):
		return object(dec, v, path, kind, nil)
	}
	return fmt.Errorf("json: %s is not an object", path)
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// hasLimitedList says whether the rows at kind hold a list of listLimits.
func hasLimitedList(kind string) bool {
	for k := range listLimits {
		if strings.HasPrefix(k, kind+".") {
			return true
		}
	}
	return false
}

type structField struct {
	index int
	name  string
}

type structFields struct{ byName map[string]structField }

var fieldCache sync.Map // reflect.Type → structFields

// fieldsOf maps the JSON names of t's exported fields to the fields.
func fieldsOf(t reflect.Type) structFields {
	if f, ok := fieldCache.Load(t); ok {
		return f.(structFields)
	}
	fs := structFields{byName: map[string]structField{}}
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		fs.byName[name] = structField{index: i, name: name}
	}
	fieldCache.Store(t, fs)
	return fs
}
