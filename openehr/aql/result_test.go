package aql_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aql"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
)

// resultDecoder is one way a result set is decoded: v1 encoding/json, a
// direct call of its UnmarshalJSON method, encoding/json/v2, and
// canjson.Unmarshal, which is what the query client decodes a response body
// with. v1 marks the decoders that read the document as v1 encoding/json does.
type resultDecoder struct {
	name string
	v1   bool
	fn   func(data []byte, v any) error
}

var resultDecoders = []resultDecoder{
	{name: "v1", v1: true, fn: func(data []byte, v any) error { return json.Unmarshal(data, v) }},
	{name: "method", v1: true, fn: func(data []byte, v any) error {
		u, ok := v.(json.Unmarshaler)
		if !ok {
			return fmt.Errorf("%T has no UnmarshalJSON method", v)
		}
		return u.UnmarshalJSON(data)
	}},
	{name: "v2", fn: func(data []byte, v any) error { return jsonv2.Unmarshal(data, v) }},
	{name: "canjson", fn: func(data []byte, v any) error { return canjson.Unmarshal(data, v) }},
}

func rawMsg(s string) json.RawMessage { return json.RawMessage(s) }

// diffResultSet names each field of got that differs from want.
func diffResultSet(got, want aql.ResultSet) []string {
	var d []string
	if !reflect.DeepEqual(got.Meta, want.Meta) {
		d = append(d, fmt.Sprintf("Meta = %#v, want %#v", got.Meta, want.Meta))
	}
	if got.Name != want.Name {
		d = append(d, fmt.Sprintf("Name = %q, want %q", got.Name, want.Name))
	}
	if got.Q != want.Q {
		d = append(d, fmt.Sprintf("Q = %q, want %q", got.Q, want.Q))
	}
	if !reflect.DeepEqual(got.Columns, want.Columns) {
		d = append(d, fmt.Sprintf("Columns = %#v, want %#v", got.Columns, want.Columns))
	}
	if !reflect.DeepEqual(got.Rows, want.Rows) {
		d = append(d, fmt.Sprintf("Rows = %#v, want %#v", got.Rows, want.Rows))
	}
	if !reflect.DeepEqual(got.Extras, want.Extras) {
		d = append(d, fmt.Sprintf("Extras = %s, want %s", extrasString(got.Extras), extrasString(want.Extras)))
	}
	return d
}

func extrasString(m map[string]json.RawMessage) string {
	if m == nil {
		return "nil"
	}
	var b strings.Builder
	b.WriteString("{")
	for _, k := range slices.Sorted(maps.Keys(m)) {
		fmt.Fprintf(&b, "%q: %q, ", k, m[k])
	}
	b.WriteString("}")
	return b.String()
}

// TestResultSetDecode decodes each document through every decoder into a
// zero receiver and compares the whole value.
func TestResultSetDecode(t *testing.T) {
	t.Parallel()
	const wellFormed = `{
	  "meta": {"_href": "h", "_type": "RESULTSET", "_schema_version": "1.0.4", "_created": "c",
	           "_generator": "g", "_executed_aql": "SELECT 1", "_custom": {"k": [1, 2]}},
	  "name": "n",
	  "q": "SELECT 1",
	  "columns": [{"name": "#0", "path": "/ehr_id/value"}, {"name": "#1"}],
	  "rows": [["abc", {"_type": "DV_QUANTITY", "magnitude": 1.5}, 7, true, null, [1, "x"], 9007199254740993]],
	  "extra_field": true,
	  "nothing": null,
	  "obj": {"a": [1, 2]}
	}`
	wantWellFormed := aql.ResultSet{
		Meta: aql.ResultMeta{
			Href: "h", Type: "RESULTSET", SchemaVersion: "1.0.4", Created: "c",
			Generator: "g", ExecutedAQL: "SELECT 1",
			Extras: map[string]json.RawMessage{"_custom": rawMsg(`{"k": [1, 2]}`)},
		},
		Name:    "n",
		Q:       "SELECT 1",
		Columns: []aql.Column{{Name: "#0", Path: "/ehr_id/value"}, {Name: "#1"}},
		Rows: [][]aql.ResultCell{{
			"abc",
			map[string]any{"_type": "DV_QUANTITY", "magnitude": 1.5},
			float64(7),
			true,
			nil,
			[]any{float64(1), "x"},
			float64(9007199254740993),
		}},
		Extras: map[string]json.RawMessage{
			"extra_field": rawMsg(`true`),
			"nothing":     rawMsg(`null`),
			"obj":         rawMsg(`{"a": [1, 2]}`),
		},
	}

	tests := []struct {
		name string
		doc  string
		want aql.ResultSet
	}{
		{name: "well-formed set", doc: wellFormed, want: wantWellFormed},
		{
			name: "no unknown member leaves Extras nil",
			doc:  `{"meta": {"_type": "RESULTSET"}, "q": "SELECT 1", "rows": [["a"]]}`,
			want: aql.ResultSet{Meta: aql.ResultMeta{Type: "RESULTSET"}, Q: "SELECT 1", Rows: [][]aql.ResultCell{{"a"}}},
		},
		{name: "rows null", doc: `{"rows": null}`, want: aql.ResultSet{}},
		{name: "rows absent", doc: `{"q": "x"}`, want: aql.ResultSet{Q: "x"}},
		{name: "rows empty", doc: `{"rows": []}`, want: aql.ResultSet{Rows: [][]aql.ResultCell{}}},
		{name: "meta null", doc: `{"meta": null}`, want: aql.ResultSet{}},
		{name: "empty object", doc: `{}`, want: aql.ResultSet{}},
		{name: "null document", doc: `null`, want: aql.ResultSet{}},
		{
			// An underscore is part of the name: "type" is not "_type".
			name: "meta member without its underscore",
			doc:  `{"meta": {"type": "T"}}`,
			want: aql.ResultSet{Meta: aql.ResultMeta{Extras: map[string]json.RawMessage{"type": rawMsg(`"T"`)}}},
		},
	}
	for _, tc := range tests {
		for _, d := range resultDecoders {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				t.Parallel()
				var got aql.ResultSet
				if err := d.fn([]byte(tc.doc), &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				for _, line := range diffResultSet(got, tc.want) {
					t.Error(line)
				}
				if tc.want.Rows != nil && got.Rows == nil {
					t.Error("Rows is nil, want a non-nil slice")
				}
			})
		}
	}
}

// TestResultSetDecodeReplacesReceiver decodes into a receiver that already
// holds fields and Extras: nothing of the old value survives.
func TestResultSetDecodeReplacesReceiver(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		doc  string
		want aql.ResultSet
	}{
		{name: "object", doc: `{"q": "new"}`, want: aql.ResultSet{Q: "new"}},
		{
			name: "object with meta",
			doc:  `{"meta": {"_type": "NEW"}, "rows": []}`,
			want: aql.ResultSet{Meta: aql.ResultMeta{Type: "NEW"}, Rows: [][]aql.ResultCell{}},
		},
		{name: "null", doc: `null`, want: aql.ResultSet{}},
	}
	for _, tc := range tests {
		for _, d := range resultDecoders {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				t.Parallel()
				got := aql.ResultSet{
					Meta: aql.ResultMeta{
						Type: "OLD", Created: "old",
						Extras: map[string]json.RawMessage{"old_meta": rawMsg(`1`)},
					},
					Name:    "old",
					Q:       "old",
					Columns: []aql.Column{{Name: "old"}},
					Rows:    [][]aql.ResultCell{{"old"}},
					Extras:  map[string]json.RawMessage{"old": rawMsg(`1`)},
				}
				if err := d.fn([]byte(tc.doc), &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				for _, line := range diffResultSet(got, tc.want) {
					t.Error(line)
				}
			})
		}
	}
}

// TestResultSetDecodeMemberNameCase pins how a member whose name differs
// from a documented one only by letter case is read, per decoder.
func TestResultSetDecodeMemberNameCase(t *testing.T) {
	t.Parallel()
	const doc = `{"Q": "SELECT 1", "Rows": [["a"]], "meta": {"_TYPE": "RESULTSET"}}`
	// v1 matches the documented name case-insensitively and fills the field;
	// a v2 decoder matches it exactly and keeps the member in Extras only.
	filled := aql.ResultSet{
		Meta: aql.ResultMeta{Type: "RESULTSET"},
		Q:    "SELECT 1",
		Rows: [][]aql.ResultCell{{"a"}},
	}
	kept := aql.ResultSet{
		Meta: aql.ResultMeta{
			Extras: map[string]json.RawMessage{"_TYPE": rawMsg(`"RESULTSET"`)},
		},
		Extras: map[string]json.RawMessage{
			"Q":    rawMsg(`"SELECT 1"`),
			"Rows": rawMsg(`[["a"]]`),
		},
	}
	want := map[string]aql.ResultSet{
		"v1":      filled,
		"method":  filled,
		"v2":      kept,
		"canjson": kept,
	}
	for _, d := range resultDecoders {
		t.Run(d.name, func(t *testing.T) {
			t.Parallel()
			var got aql.ResultSet
			if err := d.fn([]byte(doc), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			for _, line := range diffResultSet(got, want[d.name]) {
				t.Error(line)
			}
		})
	}
}

// TestResultMetaDecodeMemberNameCase pins the same per-decoder matching for
// the metadata decoded on its own, outside a result set.
func TestResultMetaDecodeMemberNameCase(t *testing.T) {
	t.Parallel()
	const doc = `{"_TYPE": "RESULTSET", "x": "y"}`
	filled := aql.ResultMeta{
		Type:   "RESULTSET",
		Extras: map[string]json.RawMessage{"x": rawMsg(`"y"`)},
	}
	kept := aql.ResultMeta{
		Extras: map[string]json.RawMessage{"_TYPE": rawMsg(`"RESULTSET"`), "x": rawMsg(`"y"`)},
	}
	want := map[string]aql.ResultMeta{
		"v1":      filled,
		"method":  filled,
		"v2":      kept,
		"canjson": kept,
	}
	for _, d := range resultDecoders {
		t.Run(d.name, func(t *testing.T) {
			t.Parallel()
			var got aql.ResultMeta
			if err := d.fn([]byte(doc), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !reflect.DeepEqual(got, want[d.name]) {
				t.Errorf("Meta = %#v, want %#v", got, want[d.name])
			}
		})
	}
}

// TestResultSetDecodeStrictness pins duplicate member names and invalid
// UTF-8: v1 reads them its own way, a v2 decoder refuses them.
func TestResultSetDecodeStrictness(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		doc     string
		wantV1  aql.ResultSet
		wantDup bool // the v2 refusal is a duplicate name, else invalid UTF-8
	}{
		{
			name:    "duplicate top-level member",
			doc:     `{"q": "a", "q": "b"}`,
			wantV1:  aql.ResultSet{Q: "b"},
			wantDup: true,
		},
		{
			name:    "duplicate member inside meta",
			doc:     `{"meta": {"_type": "A", "_type": "B"}}`,
			wantV1:  aql.ResultSet{Meta: aql.ResultMeta{Type: "B"}},
			wantDup: true,
		},
		{
			name:    "duplicate member inside a cell",
			doc:     `{"rows": [[{"a": 1, "a": 2}]]}`,
			wantV1:  aql.ResultSet{Rows: [][]aql.ResultCell{{map[string]any{"a": float64(2)}}}},
			wantDup: true,
		},
		{
			name:    "duplicate object member inside a cell",
			doc:     `{"rows": [[{"a": {"x": 1}, "a": {"y": 2}}]]}`,
			wantV1:  aql.ResultSet{Rows: [][]aql.ResultCell{{map[string]any{"a": map[string]any{"y": float64(2)}}}}},
			wantDup: true,
		},
		{
			name:    "duplicate unknown member",
			doc:     `{"x": 1, "x": 2}`,
			wantV1:  aql.ResultSet{Extras: map[string]json.RawMessage{"x": rawMsg(`2`)}},
			wantDup: true,
		},
		{
			name:   "invalid UTF-8 in q",
			doc:    "{\"q\": \"a\xffb\"}",
			wantV1: aql.ResultSet{Q: "a�b"},
		},
		{
			name:   "invalid UTF-8 in a cell",
			doc:    "{\"rows\": [[\"a\xffb\"]]}",
			wantV1: aql.ResultSet{Rows: [][]aql.ResultCell{{"a�b"}}},
		},
	}
	for _, tc := range tests {
		for _, d := range resultDecoders {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				t.Parallel()
				var got aql.ResultSet
				err := d.fn([]byte(tc.doc), &got)
				if d.v1 {
					if err != nil {
						t.Fatalf("decode: %v", err)
					}
					for _, line := range diffResultSet(got, tc.wantV1) {
						t.Error(line)
					}
					return
				}
				if err == nil {
					t.Fatalf("decode = nil error, want a refusal (got %#v)", got)
				}
				if tc.wantDup {
					if !errors.Is(err, jsontext.ErrDuplicateName) {
						t.Errorf("decode error = %v, want one wrapping jsontext.ErrDuplicateName", err)
					}
					return
				}
				if se, ok := errors.AsType[*jsontext.SyntacticError](err); !ok || se == nil {
					t.Errorf("decode error = %v, want a *jsontext.SyntacticError", err)
				}
			})
		}
	}
}

// TestResultSetDecodeErrors pins the error type a malformed document
// gives on each decoder.
func TestResultSetDecodeErrors(t *testing.T) {
	t.Parallel()
	isV1Type := func(err error) bool {
		e, ok := errors.AsType[*json.UnmarshalTypeError](err)
		return ok && e != nil
	}
	isV1Syntax := func(err error) bool {
		e, ok := errors.AsType[*json.SyntaxError](err)
		return ok && e != nil
	}
	isSemantic := func(err error) bool {
		e, ok := errors.AsType[*jsonv2.SemanticError](err)
		return ok && e != nil
	}
	isSyntactic := func(err error) bool {
		e, ok := errors.AsType[*jsontext.SyntacticError](err)
		return ok && e != nil
	}
	tests := []struct {
		name   string
		doc    string
		wantV1 func(error) bool
		wantV2 func(error) bool
		desc   string
	}{
		{name: "array document", doc: `[1]`, wantV1: isV1Type, wantV2: isSemantic, desc: "a type error"},
		{name: "wrong member type", doc: `{"q": 5}`, wantV1: isV1Type, wantV2: isSemantic, desc: "a type error"},
		{name: "wrong meta type", doc: `{"meta": [1]}`, wantV1: isV1Type, wantV2: isSemantic, desc: "a type error"},
		{name: "wrong cell container", doc: `{"rows": [5]}`, wantV1: isV1Type, wantV2: isSemantic, desc: "a type error"},
		{name: "trailing content", doc: `{"q": "x"} x`, wantV1: isV1Syntax, wantV2: isSyntactic, desc: "a syntax error"},
	}
	for _, tc := range tests {
		for _, d := range resultDecoders {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				t.Parallel()
				var got aql.ResultSet
				err := d.fn([]byte(tc.doc), &got)
				if err == nil {
					t.Fatalf("decode(%s) = nil error, want %s", tc.doc, tc.desc)
				}
				check := tc.wantV2
				if d.v1 {
					check = tc.wantV1
				}
				if !check(err) {
					t.Errorf("decode(%s) error = %v (%T), want %s", tc.doc, err, err, tc.desc)
				}
			})
		}
	}
}

// TestResultSetDecodeIgnoresCallerUnmarshalers decodes through a v2 call
// that carries unmarshal hooks for strings and for any value: none of them
// reaches a member of the result set.
func TestResultSetDecodeIgnoresCallerUnmarshalers(t *testing.T) {
	t.Parallel()
	const doc = `{"meta": {"_type": "RESULTSET"}, "q": "SELECT 1", "columns": [{"name": "#0"}], "rows": [["abc"]], "x": "y"}`
	hooked := jsonv2.JoinUnmarshalers(
		jsonv2.UnmarshalFromFunc(func(dec *jsontext.Decoder, s *string) error {
			if _, err := dec.ReadValue(); err != nil {
				return err
			}
			*s = "HOOKED"
			return nil
		}),
		jsonv2.UnmarshalFromFunc(func(dec *jsontext.Decoder, v *any) error {
			if _, err := dec.ReadValue(); err != nil {
				return err
			}
			*v = "HOOKED"
			return nil
		}),
	)
	var got aql.ResultSet
	if err := jsonv2.Unmarshal([]byte(doc), &got, jsonv2.WithUnmarshalers(hooked)); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := aql.ResultSet{
		Meta:    aql.ResultMeta{Type: "RESULTSET"},
		Q:       "SELECT 1",
		Columns: []aql.Column{{Name: "#0"}},
		Rows:    [][]aql.ResultCell{{"abc"}},
		Extras:  map[string]json.RawMessage{"x": rawMsg(`"y"`)},
	}
	for _, line := range diffResultSet(got, want) {
		t.Error(line)
	}

	// The metadata decoded on its own, outside a result set, is shielded
	// by its own method.
	var meta aql.ResultMeta
	if err := jsonv2.Unmarshal([]byte(`{"_type": "RESULTSET", "x": "y"}`), &meta, jsonv2.WithUnmarshalers(hooked)); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	wantMeta := aql.ResultMeta{Type: "RESULTSET", Extras: map[string]json.RawMessage{"x": rawMsg(`"y"`)}}
	if !reflect.DeepEqual(meta, wantMeta) {
		t.Errorf("standalone Meta = %#v, want %#v", meta, wantMeta)
	}
}

// TestResultSetDecodeFollowsUseNumber pins that a v1 Decoder set to keep
// numbers as written hands each numeric cell on as a json.Number, so a
// caller can keep an integer beyond float64's exact range.
func TestResultSetDecodeFollowsUseNumber(t *testing.T) {
	t.Parallel()
	dec := json.NewDecoder(strings.NewReader(`{"rows": [[9007199254740993, 1.50, "a"]]}`))
	dec.UseNumber()
	var got aql.ResultSet
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := [][]aql.ResultCell{{json.Number("9007199254740993"), json.Number("1.50"), "a"}}
	if !reflect.DeepEqual(got.Rows, want) {
		t.Errorf("Rows = %#v, want %#v", got.Rows, want)
	}
}

// resultBody builds a result set of n rows, each a version uid, a
// DV_QUANTITY with a normal range and an integer, plus one unknown
// top-level member.
func resultBody(n int) []byte {
	b := []byte(`{"meta":{"_type":"RESULTSET","_schema_version":"1.0.4","_created":"2026-12-02T10:00:00Z","_executed_aql":"SELECT c/uid/value, q, n FROM EHR e"},` +
		`"q":"SELECT c/uid/value, q, n FROM EHR e",` +
		`"columns":[{"name":"#0","path":"/uid/value"},{"name":"q"},{"name":"n"}],` +
		`"vendor_trace":{"id":"t-1","ms":12},"rows":[`)
	for i := range n {
		if i > 0 {
			b = append(b, ',')
		}
		b = fmt.Appendf(b, `["%08x-1111-4222-8333-444455556666::example.org::1",`+
			`{"_type":"DV_QUANTITY","magnitude":%d.5,"units":"mm[Hg]","precision":1,`+
			`"normal_range":{"_type":"DV_INTERVAL",`+
			`"lower":{"_type":"DV_QUANTITY","magnitude":90,"units":"mm[Hg]"},`+
			`"upper":{"_type":"DV_QUANTITY","magnitude":140,"units":"mm[Hg]"},`+
			`"lower_included":true,"upper_included":true}},%d]`, i, 100+i%50, i)
	}
	return append(b, "]}"...)
}

func BenchmarkResultSetDecode(b *testing.B) {
	body := resultBody(10000)
	benches := []struct {
		name string
		fn   func([]byte, any) error
	}{
		{name: "v1", fn: func(data []byte, v any) error { return json.Unmarshal(data, v) }},
		{name: "v2", fn: func(data []byte, v any) error { return jsonv2.Unmarshal(data, v) }},
	}
	for _, bc := range benches {
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				var rs aql.ResultSet
				if err := bc.fn(body, &rs); err != nil {
					b.Fatal(err)
				}
				if len(rs.Rows) != 10000 || len(rs.Extras) != 1 {
					b.Fatalf("decoded %d rows and %d extras, want 10000 and 1", len(rs.Rows), len(rs.Extras))
				}
			}
		})
	}
}
