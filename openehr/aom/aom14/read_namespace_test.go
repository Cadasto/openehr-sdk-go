package aom14_test

// REQ-056 (wire.md § REQ-056, namespaces) and REQ-111 (clinical-modeling.md,
// "What the reader tolerates"): canxml.WithDocumentNamespace, given to
// aom14.ReadOperationalTemplate, reports the openEHR namespace of the
// template the caller passed, whichever reading decodes it, and the
// reading of a template does not depend on which of the two namespaces it
// is written in.

import (
	"bytes"
	"slices"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canxml"
)

// TestREQ056_ReaderReportsTheTemplatesNamespace pins that
// ReadOperationalTemplate with WithDocumentNamespace reports NSv2, once, for
// a template written in the http://schemas.openehr.org/v2 namespace, with
// elements in no namespace or in a namespace of no openEHR schema among
// them, whether or not it needs a second reading, and NSDefault for a
// template whose elements use both openEHR namespaces, which canonical XML
// refuses and the reader reads as the v1 one, whichever of the two it meets
// first. Each reads as its v1 spelling reads, in the default and the strict
// mode.
//
// Can-fail control: rebind every v2 declaration to the v1 namespace in
// tolerate, as before, and a v2 template that needs a second reading
// reports NSDefault; rebind a foreign default namespace to the v1 one in a v2
// template, and its second reading is refused as a document whose elements
// use both namespaces.
func TestREQ056_ReaderReportsTheTemplatesNamespace(t *testing.T) {
	t.Parallel()
	inV2 := func(data []byte) []byte { return bytes.ReplaceAll(data, []byte(nsV1), []byte(nsV2)) }
	inV1 := func(data []byte) []byte { return bytes.ReplaceAll(data, []byte(nsV2), []byte(nsV1)) }
	// declaring returns data with its first <definition> declaring ns as its
	// default namespace.
	declaring := func(data []byte, ns string) []byte {
		return bytes.Replace(data, []byte("<definition>"), []byte(`<definition xmlns="`+ns+`">`), 1)
	}
	everyMode := readerFixture(t, "values-every-mode.opt")
	defaultMode := readerFixture(t, "default-mode-readings.opt")
	foreign := readerFixture(t, "foreign-namespaces.opt")
	rootForeign := readerFixture(t, "root-namespace.opt")
	cases := []struct {
		name string
		in   []byte
		// v1 is the spelling of in whose reading in's must equal.
		v1     []byte
		modes  []string
		wantNS string
	}{
		{
			name:   "v2, read once",
			in:     readerFixture(t, "namespace-v2.opt"),
			v1:     inV1(readerFixture(t, "namespace-v2.opt")),
			modes:  []string{"default", "strict"},
			wantNS: canxml.NSv2,
		},
		{
			name:   "v2, a reading of every mode",
			in:     inV2(everyMode),
			v1:     everyMode,
			modes:  []string{"default", "strict"},
			wantNS: canxml.NSv2,
		},
		{
			name:   "v2, readings of the default mode",
			in:     inV2(defaultMode),
			v1:     defaultMode,
			modes:  []string{"default"},
			wantNS: canxml.NSv2,
		},
		{
			name:   "v2, elements in foreign namespaces",
			in:     inV2(foreign),
			v1:     foreign,
			modes:  []string{"default"},
			wantNS: canxml.NSv2,
		},
		{
			name:   "v2 below a root in a foreign namespace",
			in:     declaring(rootForeign, nsV2),
			v1:     declaring(rootForeign, nsV1),
			modes:  []string{"default"},
			wantNS: canxml.NSv2,
		},
		{
			name:   "v1 with v2 below, a reading of every mode",
			in:     declaring(everyMode, nsV2),
			v1:     everyMode,
			modes:  []string{"default", "strict"},
			wantNS: canxml.NSDefault,
		},
		{
			name:   "v2 with v1 below, a reading of every mode",
			in:     declaring(inV2(everyMode), nsV1),
			v1:     everyMode,
			modes:  []string{"default", "strict"},
			wantNS: canxml.NSDefault,
		},
		{
			name:   "v2 with v1 below, elements in foreign namespaces",
			in:     bytes.Replace(inV2(foreign), []byte("<language>"), []byte(`<language xmlns="`+nsV1+`">`), 1),
			v1:     foreign,
			modes:  []string{"default"},
			wantNS: canxml.NSDefault,
		},
	}
	for _, tc := range cases {
		for _, mode := range tc.modes {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				t.Parallel()
				opts := modes[mode]
				want, err := aom14.ReadOperationalTemplate(bytes.NewReader(tc.v1), opts...)
				if err != nil {
					t.Fatalf("ReadOperationalTemplate(the v1 spelling): %v", err)
				}
				var got []string
				report := canxml.WithDocumentNamespace(func(ns string) { got = append(got, ns) })
				readAs(t, tc.in, want, append(slices.Clone(opts), report)...)
				if len(got) != 1 || got[0] != tc.wantNS {
					t.Errorf("WithDocumentNamespace reported %q, want [%q]", got, tc.wantNS)
				}
			})
		}
	}
}
