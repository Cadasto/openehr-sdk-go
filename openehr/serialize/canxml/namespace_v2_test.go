package canxml_test

// namespace_v2_test.go: REQ-056 (wire.md § REQ-056, *Surface, element names
// and namespaces*). Decode reads an element in http://schemas.openehr.org/v1,
// in http://schemas.openehr.org/v2 or in no namespace as an openEHR element,
// refuses in every mode a value whose elements use both of the first two,
// reports the namespace a value used on request, and reads ENTRY's
// work_flow_id as workflow_id.

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canxml"
)

// nsSecret is a value the mixed documents carry inside the first element in
// the second namespace, which no refusal may quote.
const nsSecret = "secret-name-value"

// nsComposition returns a COMPOSITION with one OBSERVATION, encoded in the
// http://schemas.openehr.org/v1 namespace.
func nsComposition(t *testing.T) []byte {
	t.Helper()
	lang := rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "ISO_639-1"}, CodeString: "en"}
	c := &rm.Composition{
		ArchetypeNodeID: "openEHR-EHR-COMPOSITION.encounter.v1",
		Name:            rm.DVText{Value: nsSecret},
		Language:        lang,
		Territory:       rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "ISO_3166-1"}, CodeString: "GB"},
		Category:        rm.DVCodedText{DVText: rm.DVText{Value: "event"}, DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "openehr"}, CodeString: "433"}},
		Composer:        &rm.PartySelf{},
		Content: []rm.ContentItem{&rm.Observation{
			ArchetypeNodeID: "openEHR-EHR-OBSERVATION.blood_pressure.v2",
			Name:            rm.DVText{Value: "Blood pressure"},
			Language:        lang,
			Encoding:        rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "IANA_character-sets"}, CodeString: "UTF-8"},
			Subject:         &rm.PartySelf{},
			WorkflowID:      &rm.ObjectRef{ID: &rm.HierObjectID{Value: "a1b2"}, Namespace: "local", Type: "EHR"},
			Data: rm.History[rm.ItemStructure]{
				ArchetypeNodeID: "at0001",
				Name:            rm.DVText{Value: "history"},
				Origin:          rm.DVDateTime{Value: "2026-12-14T10:00:00Z"},
			},
		}},
	}
	data, err := canxml.Marshal(c)
	if err != nil {
		t.Fatalf("canxml.Marshal: %v", err)
	}
	if !bytes.Contains(data, []byte(`xmlns="`+canxml.NSDefault+`"`)) {
		t.Fatalf("canxml.Marshal wrote no default namespace %s:\n%s", canxml.NSDefault, data)
	}
	return data
}

// inV2 returns data, a document in the http://schemas.openehr.org/v1
// namespace, with that namespace replaced by http://schemas.openehr.org/v2.
func inV2(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte(canxml.NSDefault), []byte(canxml.NSv2))
}

// withNamespaceOn returns data with xmlns="ns" added to the first start tag
// named elem, which then and every element inside it that declares no other
// default namespace lie in ns.
func withNamespaceOn(t *testing.T, data []byte, elem, ns string) []byte {
	t.Helper()
	for _, open := range []string{"<" + elem + ">", "<" + elem + " "} {
		if i := bytes.Index(data, []byte(open)); i >= 0 {
			at := i + 1 + len(elem)
			return joined(data[:at], []byte(` xmlns="`+ns+`"`), data[at:])
		}
	}
	t.Fatalf("the document holds no <%s>", elem)
	return nil
}

// nsDecodes are the ways a test decodes a whole document: Unmarshal and a
// Decoder, each in the default mode, with WithStrict and with WithUnmatched,
// and a Decoder over a reader it can seek in and over ones it cannot.
var nsDecodes = map[string]func(data []byte, v any) error{
	"Unmarshal": func(data []byte, v any) error { return canxml.Unmarshal(data, v) },
	"Unmarshal/WithStrict": func(data []byte, v any) error {
		return canxml.Unmarshal(data, v, canxml.WithStrict())
	},
	"Unmarshal/WithUnmatched": func(data []byte, v any) error {
		return canxml.Unmarshal(data, v, canxml.WithUnmatched(func(canxml.Path) {}))
	},
	"Unmarshal/WithMaxDepth": func(data []byte, v any) error {
		return canxml.Unmarshal(data, v, canxml.WithMaxDepth(64))
	},
	"Decoder/bytes.Reader": func(data []byte, v any) error {
		return canxml.NewDecoder(bytes.NewReader(data)).Decode(v)
	},
	"Decoder/bufio.Reader": func(data []byte, v any) error {
		return canxml.NewDecoder(bufio.NewReader(bytes.NewReader(data))).Decode(v)
	},
	"Decoder/plain reader": func(data []byte, v any) error {
		return canxml.NewDecoder(struct{ io.Reader }{bytes.NewReader(data)}).Decode(v)
	},
	"Decoder/WithStrict": func(data []byte, v any) error {
		return canxml.NewDecoder(bytes.NewReader(data), canxml.WithStrict()).Decode(v)
	},
	"Decoder/WithUnmatched": func(data []byte, v any) error {
		return canxml.NewDecoder(bytes.NewReader(data), canxml.WithUnmatched(func(canxml.Path) {})).Decode(v)
	},
	"Decoder/WithMaxDepth": func(data []byte, v any) error {
		return canxml.NewDecoder(bytes.NewReader(data), canxml.WithMaxDepth(64)).Decode(v)
	},
}

// compositionXML returns the canonical XML of c, which tells two
// decodes apart.
func compositionXML(t *testing.T, c *rm.Composition) string {
	t.Helper()
	data, err := canxml.Marshal(c)
	if err != nil {
		t.Fatalf("canxml.Marshal: %v", err)
	}
	return string(data)
}

// TestREQ056_XMLDecodeReadsTheV2Namespace pins that every decode reads a
// document in the http://schemas.openehr.org/v2 namespace as the same
// document in the http://schemas.openehr.org/v1 one, and finds nothing in it
// unmatched, and so does a document whose elements in no namespace sit
// beside elements in either.
func TestREQ056_XMLDecodeReadsTheV2Namespace(t *testing.T) {
	t.Parallel()
	v1 := nsComposition(t)
	want := new(rm.Composition)
	if err := canxml.Unmarshal(v1, want); err != nil {
		t.Fatalf("canxml.Unmarshal(v1) = %v; want nil", err)
	}
	inputs := map[string][]byte{
		"v2":                      inV2(v1),
		"v2 beside no namespace":  withNamespaceOn(t, inV2(v1), "language", ""),
		"v1 beside no namespace":  withNamespaceOn(t, v1, "language", ""),
		"no namespace beside v2":  withNamespaceOn(t, bytes.Replace(v1, []byte(` xmlns="`+canxml.NSDefault+`"`), nil, 1), "content", canxml.NSv2),
		"v2 under a prefix":       bytes.ReplaceAll(bytes.ReplaceAll(inV2(v1), []byte("<"), []byte("<oe:")), []byte("<oe:/"), []byte("</oe:")),
		"v2 below a foreign root": bytes.Replace(inV2(v1), []byte(`<composition `), []byte(`<composition xmlns:x="urn:x" `), 1),
	}
	// Under a prefix, the root declares it.
	inputs["v2 under a prefix"] = bytes.Replace(inputs["v2 under a prefix"], []byte(`xmlns="`+canxml.NSv2+`"`), []byte(`xmlns:oe="`+canxml.NSv2+`"`), 1)
	for name, in := range inputs {
		for mode, decode := range nsDecodes {
			t.Run(name+"/"+mode, func(t *testing.T) {
				t.Parallel()
				got := new(rm.Composition)
				if err := decode(in, got); err != nil {
					t.Fatalf("decode = %v; want nil", err)
				}
				if g, w := compositionXML(t, got), compositionXML(t, want); g != w {
					t.Errorf("decode reads\n%s\nwant\n%s", g, w)
				}
			})
		}
		t.Run(name+"/reports nothing unmatched", func(t *testing.T) {
			t.Parallel()
			var items []string
			if err := canxml.Unmarshal(in, new(rm.Composition), canxml.WithUnmatched(func(p canxml.Path) { items = append(items, p.String()) })); err != nil {
				t.Fatalf("canxml.Unmarshal(WithUnmatched) = %v; want nil", err)
			}
			if len(items) > 0 {
				t.Errorf("canxml.Unmarshal(WithUnmatched) reported %q; want nothing", items)
			}
		})
	}
}

// TestREQ056_XMLDecodeRefusesMixedNamespaces pins that every decode refuses a
// document whose elements use both http://schemas.openehr.org/v1 and
// http://schemas.openehr.org/v2, wherever the first element in the second
// sits: below the root, with an element in no namespace between the two, in
// a primitive, and inside content the decode skips as unmatched, which a
// strict decode refuses first as such.
// The refusal wraps ErrNamespace, names the path of that element and carries
// none of the document's values.
func TestREQ056_XMLDecodeRefusesMixedNamespaces(t *testing.T) {
	t.Parallel()
	v1 := nsComposition(t)
	v2 := inV2(v1)
	cases := []struct {
		name string
		in   []byte
		path string
		// unmatched marks a case whose element in the second namespace lies
		// inside unmatched content, which a strict decode refuses first.
		unmatched bool
	}{
		{
			name: "a v2 member below a v1 root",
			in:   withNamespaceOn(t, v1, "name", canxml.NSv2),
			path: "/composition[1]/name[1]",
		},
		{
			name: "a v1 member below a v2 root",
			in:   withNamespaceOn(t, v2, "name", canxml.NSDefault),
			path: "/composition[1]/name[1]",
		},
		{
			name: "a v2 element below one in no namespace",
			in: bytes.Replace(withNamespaceOn(t, v1, "language", ""),
				[]byte("<code_string>en</code_string>"), []byte(`<code_string xmlns="`+canxml.NSv2+`">en</code_string>`), 1),
			path: "/composition[1]/language[1]/code_string[1]",
		},
		{
			name: "a v2 primitive",
			in:   bytes.Replace(v1, []byte("<value>"+nsSecret+"</value>"), []byte(`<value xmlns="`+canxml.NSv2+`">`+nsSecret+`</value>`), 1),
			path: "/composition[1]/name[1]/value[1]",
		},
		{
			name: "a v2 element inside unmatched content",
			in: bytes.Replace(v1, []byte("<language>"),
				[]byte(`<x-note xmlns="urn:x"><y xmlns="`+canxml.NSv2+`">`+nsSecret+`</y></x-note><language>`), 1),
			path:      "/composition[1]/x-note[1]/y[1]",
			unmatched: true,
		},
		{
			name: "a v2 work_flow_id of an entry in the content",
			in: withNamespaceOn(t, bytes.Replace(bytes.Replace(v1,
				[]byte("<workflow_id "), []byte("<work_flow_id "), 1), []byte("</workflow_id>"), []byte("</work_flow_id>"), 1),
				"work_flow_id", canxml.NSv2),
			path: "/composition[1]/content[1]/work_flow_id[1]",
		},
	}
	for _, tc := range cases {
		for mode, decode := range nsDecodes {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				t.Parallel()
				err := decode(tc.in, new(rm.Composition))
				if tc.unmatched && strings.HasSuffix(mode, "WithStrict") {
					if !errors.Is(err, canxml.ErrUnknownElement) {
						t.Errorf("decode = %v; want an error wrapping canxml.ErrUnknownElement", err)
					}
					return
				}
				if !errors.Is(err, canxml.ErrNamespace) {
					t.Fatalf("decode = %v; want an error wrapping canxml.ErrNamespace", err)
				}
				de, ok := errors.AsType[*canxml.DecodeError](err)
				if !ok || de == nil {
					t.Fatalf("decode = %v (%T); want a *canxml.DecodeError", err, err)
				}
				if de.Path != tc.path {
					t.Errorf("decode refused %q; want %q", de.Path, tc.path)
				}
				if errors.Is(err, canxml.ErrUnknownElement) {
					t.Errorf("decode = %v; want no canxml.ErrUnknownElement: the element is no unmatched content", err)
				}
				if strings.Contains(err.Error(), nsSecret) {
					t.Errorf("decode = %q; want no value of the document", err)
				}
			})
		}
	}
}

// TestREQ056_XMLDecodeRefusesMixedNamespacesInAStream pins that a Decoder
// given no option refuses the second value of a stream when it mixes the two
// namespaces, after a first value in v1 and with each reader it reads
// through, and decodes a value in v2 after one in v1.
func TestREQ056_XMLDecodeRefusesMixedNamespacesInAStream(t *testing.T) {
	t.Parallel()
	v1 := nsComposition(t)
	mixed := withNamespaceOn(t, v1, "name", canxml.NSv2)
	for reader, open := range streamReaders {
		t.Run(reader, func(t *testing.T) {
			t.Parallel()
			dec := canxml.NewDecoder(open(joined(v1, inV2(v1), mixed)))
			for i := range 2 {
				if err := dec.Decode(new(rm.Composition)); err != nil {
					t.Fatalf("Decode of value %d = %v; want nil", i+1, err)
				}
			}
			if err := dec.Decode(new(rm.Composition)); !errors.Is(err, canxml.ErrNamespace) {
				t.Errorf("Decode of the mixed value = %v; want an error wrapping canxml.ErrNamespace", err)
			}
		})
	}
}

// TestREQ056_XMLWithDocumentNamespace pins that WithDocumentNamespace passes
// the namespace a decoded value's elements use, once per value, NSv2 for one
// whose elements in no namespace sit beside elements in v2 too, and "" for
// one with no element in either; that a refused decode does not call it; and
// that a nil function is no option.
func TestREQ056_XMLWithDocumentNamespace(t *testing.T) {
	t.Parallel()
	v1 := nsComposition(t)
	none := bytes.Replace(v1, []byte(` xmlns="`+canxml.NSDefault+`"`), nil, 1)
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"v1", v1, canxml.NSDefault},
		{"v2", inV2(v1), canxml.NSv2},
		{"no namespace", none, ""},
		{"no namespace beside v2", withNamespaceOn(t, none, "content", canxml.NSv2), canxml.NSv2},
		{"v2 beside a foreign one", withNamespaceOn(t, inV2(v1), "language", "urn:x"), canxml.NSv2},
	}
	type decode func(data []byte, v any, fn func(string)) error
	decodes := map[string]decode{
		"Unmarshal": func(data []byte, v any, fn func(string)) error {
			return canxml.Unmarshal(data, v, canxml.WithDocumentNamespace(fn))
		},
		"Unmarshal/WithMaxDepth": func(data []byte, v any, fn func(string)) error {
			return canxml.Unmarshal(data, v, canxml.WithMaxDepth(64), canxml.WithDocumentNamespace(fn))
		},
		"Decoder": func(data []byte, v any, fn func(string)) error {
			return canxml.NewDecoder(bytes.NewReader(data), canxml.WithDocumentNamespace(fn)).Decode(v)
		},
		"Decoder/WithUnmatched": func(data []byte, v any, fn func(string)) error {
			return canxml.NewDecoder(bytes.NewReader(data), canxml.WithUnmatched(func(canxml.Path) {}), canxml.WithDocumentNamespace(fn)).Decode(v)
		},
	}
	for mode, decode := range decodes {
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				var got []string
				if err := decode(tc.in, new(rm.Composition), func(ns string) { got = append(got, ns) }); err != nil {
					t.Fatalf("decode = %v; want nil", err)
				}
				if len(got) != 1 || got[0] != tc.want {
					t.Errorf("WithDocumentNamespace got %q; want [%q]", got, tc.want)
				}
			})
		}
		t.Run(mode+"/refused", func(t *testing.T) {
			t.Parallel()
			var got []string
			err := decode(withNamespaceOn(t, v1, "name", canxml.NSv2), new(rm.Composition), func(ns string) { got = append(got, ns) })
			if !errors.Is(err, canxml.ErrNamespace) {
				t.Fatalf("decode = %v; want an error wrapping canxml.ErrNamespace", err)
			}
			if len(got) > 0 {
				t.Errorf("WithDocumentNamespace got %q on a refused decode; want no call", got)
			}
		})
		t.Run(mode+"/nil", func(t *testing.T) {
			t.Parallel()
			if err := decode(inV2(v1), new(rm.Composition), nil); err != nil {
				t.Errorf("decode(WithDocumentNamespace(nil)) = %v; want nil", err)
			}
		})
	}
	t.Run("a stream reports each value", func(t *testing.T) {
		t.Parallel()
		var got []string
		dec := canxml.NewDecoder(bytes.NewReader(joined(v1, inV2(v1), none)), canxml.WithDocumentNamespace(func(ns string) { got = append(got, ns) }))
		for i := range 3 {
			if err := dec.Decode(new(rm.Composition)); err != nil {
				t.Fatalf("Decode of value %d = %v; want nil", i+1, err)
			}
		}
		if want := []string{canxml.NSDefault, canxml.NSv2, ""}; strings.Join(got, " ") != strings.Join(want, " ") || len(got) != len(want) {
			t.Errorf("WithDocumentNamespace got %q; want %q", got, want)
		}
	})
}

// workflowEntry is one ENTRY class: its element name, a value to decode it
// into, and the workflow_id the value holds.
type workflowEntry struct {
	elem     string
	value    func() any
	workflow func(v any) rm.ObjectRefLike
}

// workflowEntries are the ENTRY classes that carry workflow_id.
var workflowEntries = []workflowEntry{
	{"observation", func() any { return new(rm.Observation) }, func(v any) rm.ObjectRefLike { return v.(*rm.Observation).WorkflowID }},
	{"evaluation", func() any { return new(rm.Evaluation) }, func(v any) rm.ObjectRefLike { return v.(*rm.Evaluation).WorkflowID }},
	{"instruction", func() any { return new(rm.Instruction) }, func(v any) rm.ObjectRefLike { return v.(*rm.Instruction).WorkflowID }},
	{"action", func() any { return new(rm.Action) }, func(v any) rm.ObjectRefLike { return v.(*rm.Action).WorkflowID }},
	{"admin_entry", func() any { return new(rm.AdminEntry) }, func(v any) rm.ObjectRefLike { return v.(*rm.AdminEntry).WorkflowID }},
}

// workflowRef returns a workflow member element named elem whose id is id.
func workflowRef(elem, id string) string {
	return `<` + elem + `><id xsi:type="HIER_OBJECT_ID"><value>` + id + `</value></id><namespace>local</namespace><type>EHR</type></` + elem + `>`
}

// TestREQ056_XMLWorkFlowIDReadsAsWorkflowID pins that each ENTRY class reads
// a work_flow_id element, the spelling of the ITS-XML schemas of the
// http://schemas.openehr.org/v1 namespace, as workflow_id, in either openEHR
// namespace and in none; that a second element of either spelling is a
// repeat of the single-valued member, unmatched content that leaves the first
// one's value; and that the encoder writes workflow_id only.
func TestREQ056_XMLWorkFlowIDReadsAsWorkflowID(t *testing.T) {
	t.Parallel()
	for _, e := range workflowEntries {
		for ns, decl := range map[string]string{"v1": ` xmlns="` + canxml.NSDefault + `"`, "v2": ` xmlns="` + canxml.NSv2 + `"`, "none": ""} {
			doc := func(members string) []byte {
				return []byte(`<` + e.elem + decl + ` xmlns:xsi="` + canxml.NSXSI + `" archetype_node_id="at1"><name><value>n</value></name>` + members + `</` + e.elem + `>`)
			}
			id := func(t *testing.T, v any) string {
				t.Helper()
				ref, ok := e.workflow(v).(*rm.ObjectRef)
				if !ok || ref == nil {
					t.Fatalf("workflow_id = %#v; want an *rm.ObjectRef", e.workflow(v))
				}
				hid, ok := ref.ID.(*rm.HierObjectID)
				if !ok || hid == nil {
					t.Fatalf("workflow_id id = %#v; want an *rm.HierObjectID", ref.ID)
				}
				return hid.Value
			}
			t.Run(e.elem+"/"+ns+"/work_flow_id", func(t *testing.T) {
				t.Parallel()
				v := e.value()
				var items []string
				if err := canxml.Unmarshal(doc(workflowRef("work_flow_id", "old")), v, canxml.WithUnmatched(func(p canxml.Path) { items = append(items, p.String()) })); err != nil {
					t.Fatalf("canxml.Unmarshal = %v; want nil", err)
				}
				if got := id(t, v); got != "old" {
					t.Errorf("workflow_id id = %q; want %q", got, "old")
				}
				if len(items) > 0 {
					t.Errorf("canxml.Unmarshal reported %q unmatched; want nothing", items)
				}
				out, err := canxml.Marshal(v)
				if err != nil {
					t.Fatalf("canxml.Marshal: %v", err)
				}
				if bytes.Contains(out, []byte("work_flow_id")) || !bytes.Contains(out, []byte("<workflow_id ")) {
					t.Errorf("canxml.Marshal wrote\n%s\nwant workflow_id and no work_flow_id", out)
				}
			})
			for _, order := range [][2]string{{"workflow_id", "work_flow_id"}, {"work_flow_id", "workflow_id"}} {
				t.Run(e.elem+"/"+ns+"/"+order[0]+" then "+order[1], func(t *testing.T) {
					t.Parallel()
					v := e.value()
					var items []string
					in := doc(workflowRef(order[0], "first") + workflowRef(order[1], "second"))
					if err := canxml.Unmarshal(in, v, canxml.WithUnmatched(func(p canxml.Path) { items = append(items, p.String()) })); err != nil {
						t.Fatalf("canxml.Unmarshal = %v; want nil", err)
					}
					if got := id(t, v); got != "first" {
						t.Errorf("workflow_id id = %q; want %q, the first element's", got, "first")
					}
					want := "/" + e.elem + "[1]/" + order[1] + "[1]"
					if len(items) != 1 || items[0] != want {
						t.Errorf("canxml.Unmarshal reported %q unmatched; want [%q]", items, want)
					}
				})
			}
		}
	}
}

// TestREQ056_XMLScopedDecodeReadsAV2Choice pins that a decode that follows the
// elements without a tracker, a Decoder given WithMaxDepth, reads an
// operational template in the v2 namespace whose C_DV_ORDINAL symbols take a
// choice of shapes, which the decode reads ahead and replays, as the same
// template in the v1 one.
func TestREQ056_XMLScopedDecodeReadsAV2Choice(t *testing.T) {
	t.Parallel()
	v1 := readCorpus(t, "templates/Test_dv_ordinal_with_constraints.v0.opt")
	if !bytes.Contains(v1, []byte("C_DV_ORDINAL")) {
		t.Fatal("the template holds no C_DV_ORDINAL")
	}
	read := func(data []byte) string {
		t.Helper()
		ot := new(aom14.OperationalTemplate)
		if err := canxml.NewDecoder(bytes.NewReader(data), canxml.WithMaxDepth(1000)).Decode(ot); err != nil {
			t.Fatalf("Decoder(WithMaxDepth).Decode = %v; want nil", err)
		}
		out, err := canxml.Marshal(ot)
		if err != nil {
			t.Fatalf("canxml.Marshal: %v", err)
		}
		return string(out)
	}
	if g, w := read(inV2(v1)), read(v1); g != w {
		t.Errorf("the v2 template reads\n%s\nwant its v1 reading\n%s", g, w)
	}
}
