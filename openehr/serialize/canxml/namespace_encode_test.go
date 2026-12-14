package canxml_test

// namespace_encode_test.go: REQ-056 (wire.md § REQ-056, *Surface, element
// names and namespaces*). The encoder writes the default namespace
// http://schemas.openehr.org/v1 unless the caller asks for
// http://schemas.openehr.org/v2, which changes the root's xmlns value and
// nothing else, and refuses a request for any other namespace.

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canxml"
)

// encodeCase is one value the namespace tests encode: a fresh copy of it, and
// an empty value of its type to decode into.
type encodeCase struct {
	name  string
	value func(t *testing.T) any
	into  func() any
}

// decodedCorpus returns a function that decodes the corpus document rel into
// the value into returns.
func decodedCorpus(rel string, into func() any) func(t *testing.T) any {
	return func(t *testing.T) any {
		t.Helper()
		v := into()
		if err := canxml.Unmarshal(readCorpus(t, rel), v); err != nil {
			t.Fatalf("canxml.Unmarshal(%s) = %v; want nil", rel, err)
		}
		return v
	}
}

// encodeCases are a composition with entries, an EHR_STATUS, an operational
// template, whose root takes another name than its class, and a data value.
func encodeCases() []encodeCase {
	return []encodeCase{
		{
			name:  "COMPOSITION",
			value: decodedCorpus("compositions/BMI.xml", func() any { return new(rm.Composition) }),
			into:  func() any { return new(rm.Composition) },
		},
		{
			name: "EHR_STATUS",
			value: func(*testing.T) any {
				return &rm.EHRStatus{
					ArchetypeNodeID: "openEHR-EHR-EHR_STATUS.generic.v1",
					Name:            &rm.DVText{Value: "EHR Status"},
					Subject:         rm.PartySelf{},
					IsModifiable:    true,
					IsQueryable:     true,
				}
			},
			into: func() any { return new(rm.EHRStatus) },
		},
		{
			name:  "OPERATIONAL_TEMPLATE",
			value: decodedCorpus("templates/BMI.opt", func() any { return new(aom14.OperationalTemplate) }),
			into:  func() any { return new(aom14.OperationalTemplate) },
		},
		{
			name:  "DV_QUANTITY",
			value: func(*testing.T) any { return &rm.DVQuantity{Magnitude: 80.5, Units: "kg"} },
			into:  func() any { return new(rm.DVQuantity) },
		},
	}
}

// encoders are the two encode entry points, each given opts.
var encoders = map[string]func(v any, opts ...canxml.EncoderOption) ([]byte, error){
	"Marshal": canxml.Marshal,
	"MarshalIndent": func(v any, opts ...canxml.EncoderOption) ([]byte, error) {
		return canxml.MarshalIndent(v, "", "  ", opts...)
	},
}

// xmlnsAttr is the root's default namespace declaration for ns.
func xmlnsAttr(ns string) []byte { return []byte(`xmlns="` + ns + `"`) }

// TestREQ056_XMLEncodeWritesV2OnRequest pins that an encode given
// WithNamespace(NSv2) writes the document an encode without it writes, byte
// for byte, but for the root's default namespace declaration, which names
// http://schemas.openehr.org/v2 in place of http://schemas.openehr.org/v1.
func TestREQ056_XMLEncodeWritesV2OnRequest(t *testing.T) {
	t.Parallel()
	for _, c := range encodeCases() {
		for enc, encode := range encoders {
			t.Run(c.name+"/"+enc, func(t *testing.T) {
				t.Parallel()
				v := c.value(t)
				v1, err := encode(v)
				if err != nil {
					t.Fatalf("%s() = %v; want nil", enc, err)
				}
				v2, err := encode(v, canxml.WithNamespace(canxml.NSv2))
				if err != nil {
					t.Fatalf("%s(WithNamespace(NSv2)) = %v; want nil", enc, err)
				}
				if n := bytes.Count(v1, []byte(canxml.NSDefault)); n != 1 {
					t.Fatalf("%s() names %s %d times; want once, on the root", enc, canxml.NSDefault, n)
				}
				if bytes.Contains(v2, []byte(canxml.NSDefault)) {
					t.Errorf("%s(WithNamespace(NSv2)) names %s:\n%s", enc, canxml.NSDefault, v2)
				}
				if want := bytes.Replace(v1, xmlnsAttr(canxml.NSDefault), xmlnsAttr(canxml.NSv2), 1); !bytes.Equal(v2, want) {
					t.Errorf("%s(WithNamespace(NSv2)) wrote\n%s\nwant\n%s", enc, v2, want)
				}
			})
		}
	}
}

// TestREQ056_XMLEncodeDefaultsToV1 pins that an encode given no namespace, a
// nil option or WithNamespace(NSDefault) declares
// http://schemas.openehr.org/v1 on the root, and writes the same bytes in
// each case.
func TestREQ056_XMLEncodeDefaultsToV1(t *testing.T) {
	t.Parallel()
	for _, c := range encodeCases() {
		for enc, encode := range encoders {
			t.Run(c.name+"/"+enc, func(t *testing.T) {
				t.Parallel()
				v := c.value(t)
				plain, err := encode(v)
				if err != nil {
					t.Fatalf("%s() = %v; want nil", enc, err)
				}
				if !bytes.Contains(plain, xmlnsAttr(canxml.NSDefault)) {
					t.Errorf("%s() wrote no %s:\n%s", enc, xmlnsAttr(canxml.NSDefault), plain)
				}
				for name, opts := range map[string][]canxml.EncoderOption{
					"nil option":               {nil},
					"WithNamespace(NSDefault)": {canxml.WithNamespace(canxml.NSDefault)},
					"NSv2 then NSDefault":      {canxml.WithNamespace(canxml.NSv2), canxml.WithNamespace(canxml.NSDefault)},
				} {
					got, err := encode(v, opts...)
					if err != nil {
						t.Fatalf("%s(%s) = %v; want nil", enc, name, err)
					}
					if !bytes.Equal(got, plain) {
						t.Errorf("%s(%s) wrote\n%s\nwant\n%s", enc, name, got, plain)
					}
				}
			})
		}
	}
}

// TestREQ056_XMLEncodeRefusesAnotherNamespace pins that an encode asked for a
// namespace other than the two openEHR ones writes nothing and returns an
// error that wraps ErrNamespace and does not quote what it was given.
func TestREQ056_XMLEncodeRefusesAnotherNamespace(t *testing.T) {
	t.Parallel()
	const secret = "urn:secret-namespace-value"
	for _, ns := range []string{
		"",
		secret,
		canxml.NSXSI,
		"http://schemas.openehr.org/v3",
		canxml.NSDefault + "/",
		strings.ToUpper(canxml.NSv2),
	} {
		for enc, encode := range encoders {
			t.Run(enc+"/"+ns, func(t *testing.T) {
				t.Parallel()
				out, err := encode(&rm.DVText{Value: "x"}, canxml.WithNamespace(ns))
				if !errors.Is(err, canxml.ErrNamespace) {
					t.Fatalf("%s(WithNamespace(%q)) = %q, %v; want an error wrapping ErrNamespace", enc, ns, out, err)
				}
				if out != nil {
					t.Errorf("%s(WithNamespace(%q)) wrote %q; want nothing", enc, ns, out)
				}
				if ns == secret && strings.Contains(err.Error(), ns) {
					t.Errorf("%s(WithNamespace(%q)) error %q quotes the namespace", enc, ns, err)
				}
			})
		}
	}
}

// TestREQ056_XMLEncodeV2RoundTrip pins that a value encoded in
// http://schemas.openehr.org/v2 decodes to the value its v1 encoding decodes
// to, that WithDocumentNamespace reports NSv2 for it, and that encoding the
// decoded value in v2 again writes the same bytes.
func TestREQ056_XMLEncodeV2RoundTrip(t *testing.T) {
	t.Parallel()
	for _, c := range encodeCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := c.value(t)
			v1, err := canxml.Marshal(v)
			if err != nil {
				t.Fatalf("canxml.Marshal() = %v; want nil", err)
			}
			v2, err := canxml.Marshal(v, canxml.WithNamespace(canxml.NSv2))
			if err != nil {
				t.Fatalf("canxml.Marshal(WithNamespace(NSv2)) = %v; want nil", err)
			}
			want := c.into()
			if err := canxml.Unmarshal(v1, want); err != nil {
				t.Fatalf("canxml.Unmarshal(v1) = %v; want nil", err)
			}
			var got []string
			back := c.into()
			if err := canxml.Unmarshal(v2, back, canxml.WithDocumentNamespace(func(ns string) { got = append(got, ns) })); err != nil {
				t.Fatalf("canxml.Unmarshal(v2) = %v; want nil", err)
			}
			if len(got) != 1 || got[0] != canxml.NSv2 {
				t.Errorf("WithDocumentNamespace reported %q; want [%q]", got, canxml.NSv2)
			}
			if !reflect.DeepEqual(back, want) {
				t.Errorf("the v2 document decodes to %+v; want %+v", back, want)
			}
			again, err := canxml.Marshal(back, canxml.WithNamespace(canxml.NSv2))
			if err != nil {
				t.Fatalf("canxml.Marshal(decoded, WithNamespace(NSv2)) = %v; want nil", err)
			}
			if !bytes.Equal(again, v2) {
				t.Errorf("re-encoding the decoded v2 document wrote\n%s\nwant\n%s", again, v2)
			}
		})
	}
}
