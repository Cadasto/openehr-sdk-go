package simplified

// REQ-140 — underscore-prefixed RM attributes: the decode router, the encode
// hook, and the families this phase carries (`_uid`, `_link:N`,
// `_work_flow_id`, `_guideline_id`, `context/_end_time`, `context/_location`).
//
// The fixtures are hand-authored FLAT maps against the vendored PROBE-086
// corpus template, so every path and suffix spelling here is the reference
// implementation's (ADR 0014) — the same keys the upstream corpus bodies carry.

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// FLAT path fragments of the corpus template, so the tests read like the
// upstream bodies they mirror.
const (
	rmattrRoot    = "conformance-ehrbase.de.v0"
	rmattrContext = rmattrRoot + "/context"
	rmattrSection = rmattrRoot + "/conformance_section"
	rmattrObs     = rmattrSection + "/conformance_observation"
	rmattrEvent   = rmattrObs + "/any_event:0"
	rmattrElement = rmattrEvent + "/dv_quantity"
	rmattrAction  = rmattrSection + "/conformance_action"
	// The corpus template carries one collapsed ELEMENT per datatype under
	// `any_event:0`, which is how the value-decoration families reach every
	// DV_ORDERED anchor (REQ-140 Phase C1).
	rmattrCount      = rmattrEvent + "/dv_count"
	rmattrOrdinal    = rmattrEvent + "/dv_ordinal"
	rmattrProportion = rmattrEvent + "/dv_proportion"
	rmattrDateTime   = rmattrEvent + "/dv_date_time"
	rmattrText       = rmattrEvent + "/dv_text"
	rmattrCodedText  = rmattrEvent + "/dv_coded_text"
	rmattrBoolean    = rmattrEvent + "/dv_boolean"
)

// conformanceWT builds the PROBE-086 corpus Web Template and compiled
// template — the single OPT every corpus fixture instantiates.
func conformanceWT(t *testing.T) (*webtemplate.WebTemplate, *templatecompile.Compiled) {
	t.Helper()
	opt, err := readOPTFile(fixtures.FlatConformanceOpt())
	if err != nil {
		t.Fatalf("parse corpus OPT: %v", err)
	}
	c, err := templatecompile.Compile(opt)
	if err != nil {
		t.Fatalf("compile corpus OPT: %v", err)
	}
	wt, err := webtemplate.Build(c)
	if err != nil {
		t.Fatalf("build corpus Web Template: %v", err)
	}
	if wt.Tree.ID != rmattrRoot {
		t.Fatalf("corpus template root is %q, want %q — fixture changed?", wt.Tree.ID, rmattrRoot)
	}
	return wt, c
}

// rmattrBody is the minimal decodable FLAT scaffolding every case shares: the
// mandatory context plus one modelled leaf, so a case's own keys are the only
// thing under test.
func rmattrBody(extra map[string]any) map[string]any {
	body := map[string]any{
		"ctx/language":                      "en",
		"ctx/territory":                     "US",
		"ctx/time":                          "2021-12-21T14:19:31.649613+01:00",
		rmattrElement + "|magnitude":        65.9,
		rmattrElement + "|unit":             "unit",
		rmattrObs + "/any_event:0/time":     "2021-12-21T16:02:58.0094262+01:00",
		rmattrObs + "/language|code":        "en",
		rmattrObs + "/language|terminology": "ISO_639-1",
	}
	maps.Copy(body, extra)
	return body
}

// decodeRMAttr decodes a hand-authored FLAT body, failing the test on error.
func decodeRMAttr(t *testing.T, wt *webtemplate.WebTemplate, body map[string]any) *rm.Composition {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	comp, err := UnmarshalFlat(b, wt)
	if err != nil {
		t.Fatalf("UnmarshalFlat: %v", err)
	}
	return comp
}

// reencodeRMAttr re-encodes a decoded composition to a FLAT map.
func reencodeRMAttr(t *testing.T, wt *webtemplate.WebTemplate, comp *rm.Composition) map[string]any {
	t.Helper()
	b, err := MarshalFlat(comp, wt)
	if err != nil {
		t.Fatalf("MarshalFlat: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// assertRMAttrRoundTrip decodes body, re-encodes it, and asserts every `_` key
// in want comes back with the same value — the byte-exact leg REQ-140 requires
// of each family (design constraint 2: encode and decode land together).
func assertRMAttrRoundTrip(t *testing.T, wt *webtemplate.WebTemplate, want map[string]any) *rm.Composition {
	t.Helper()
	comp := decodeRMAttr(t, wt, rmattrBody(want))
	got := reencodeRMAttr(t, wt, comp)
	for _, k := range slices.Sorted(maps.Keys(want)) {
		have, ok := got[k]
		if !ok {
			t.Errorf("re-encode dropped %q; emitted keys: %v", k, slices.Sorted(maps.Keys(got)))
			continue
		}
		if !sameCtxValue(want[k], have) {
			t.Errorf("re-encode of %q = %#v, want %#v", k, have, want[k])
		}
	}
	// Nothing extra under the underscore grammar: an emitted `_` key the body
	// did not carry is a fabricated attribute.
	for _, k := range slices.Sorted(maps.Keys(got)) {
		if !strings.Contains(k, "/_") {
			continue
		}
		if _, expected := want[k]; !expected {
			t.Errorf("re-encode invented underscore key %q = %#v", k, got[k])
		}
	}
	return comp
}

// decodeRMAttrErr decodes a body expected to fail and returns the error.
func decodeRMAttrErr(t *testing.T, wt *webtemplate.WebTemplate, body map[string]any) error {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	comp, err := UnmarshalFlat(b, wt)
	if err == nil {
		t.Fatalf("UnmarshalFlat succeeded, want a typed refusal (decoded %d content items)", len(comp.Content))
	}
	return err
}

// --- _uid ---------------------------------------------------------------

// TestRMAttrUIDRoundTrip — REQ-140. `_uid` rides a bare string on any
// LOCATABLE. The concrete UID_BASED_ID subtype comes from the lexical form:
// the corpus writes an OBJECT_VERSION_ID at the composition root and a bare
// UUID (HIER_OBJECT_ID) on the ENTRY, and both must survive the round-trip as
// the subtype they arrived as.
func TestRMAttrUIDRoundTrip(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := assertRMAttrRoundTrip(t, wt, map[string]any{
		rmattrRoot + "/_uid":    "6e3a9506-b81c-4d74-a37f-1464fb7106b2::ehrbase.org::1",
		rmattrSection + "/_uid": "9fcc1c70-9349-444d-b9cb-8fa817697f5e",
		rmattrObs + "/_uid":     "aaaa1c70-9349-444d-b9cb-8fa817697f5e",
	})

	ovid, ok := comp.UID.(*rm.ObjectVersionID)
	if !ok {
		t.Fatalf("root uid = %T, want *rm.ObjectVersionID (three-part lexical form)", comp.UID)
	}
	if ovid.Value != "6e3a9506-b81c-4d74-a37f-1464fb7106b2::ehrbase.org::1" {
		t.Errorf("root uid value = %q", ovid.Value)
	}
	sec, ok := comp.Content[0].(*rm.Section)
	if !ok {
		t.Fatalf("content[0] = %T, want *rm.Section", comp.Content[0])
	}
	hier, ok := sec.UID.(*rm.HierObjectID)
	if !ok {
		t.Fatalf("section uid = %T, want *rm.HierObjectID (bare UUID)", sec.UID)
	}
	if hier.Value != "9fcc1c70-9349-444d-b9cb-8fa817697f5e" {
		t.Errorf("section uid value = %q", hier.Value)
	}
}

// TestRMAttrUIDOnCollapsedElement — REQ-140. The Web Template folds
// ELEMENT.value into its leaf node, so `<leaf>/_uid` and `<leaf>/_link:N`
// belong to the ELEMENT one attribute up (the corpus spells them exactly this
// way on `…/any_event:0/dv_quantity`). Both directions must find that owner.
func TestRMAttrUIDOnCollapsedElement(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := assertRMAttrRoundTrip(t, wt, map[string]any{
		rmattrElement + "/_uid":            "9fcc1c70-9349-444d-b9cb-8fa817697f5e",
		rmattrElement + "/_link:0|meaning": "problem related note",
		rmattrElement + "/_link:0|type":    "problem",
		rmattrElement + "/_link:0|target":  "ehr://ehr.network/347a5490-55ee-4da9-b91a-9bba710f730e",
	})
	el := firstElement(t, comp)
	if el.UID == nil {
		t.Fatal("ELEMENT uid not decoded — the collapsed leaf's owner was not resolved")
	}
	if len(el.Links) != 1 {
		t.Fatalf("ELEMENT links = %d, want 1", len(el.Links))
	}
}

// firstElement digs out the OBSERVATION's dv_quantity ELEMENT.
func firstElement(t *testing.T, comp *rm.Composition) *rm.Element {
	t.Helper()
	sec, ok := comp.Content[0].(*rm.Section)
	if !ok {
		t.Fatalf("content[0] = %T, want *rm.Section", comp.Content[0])
	}
	for _, item := range sec.Items {
		obs, ok := item.(*rm.Observation)
		if !ok {
			continue
		}
		for _, ev := range obs.Data.Events {
			pe, ok := ev.(*rm.PointEvent[rm.ItemStructure])
			if !ok {
				continue
			}
			tree, ok := pe.Data.(*rm.ItemTree)
			if !ok {
				continue
			}
			for _, it := range tree.Items {
				if el, ok := it.(*rm.Element); ok {
					return el
				}
			}
		}
	}
	t.Fatal("no ELEMENT found under the observation")
	return nil
}

// TestRMAttrUIDSubtypeMismatchRefusedOnEncode — REQ-140. `_uid` is one bare
// string, so decode re-derives the concrete subtype from the lexical form. A
// HIER_OBJECT_ID whose value is spelled like an OBJECT_VERSION_ID would come
// back as the other subtype: encode refuses rather than retyping silently.
func TestRMAttrUIDSubtypeMismatchRefusedOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := decodeRMAttr(t, wt, rmattrBody(nil))
	comp.UID = &rm.HierObjectID{Value: "6e3a9506-b81c-4d74-a37f-1464fb7106b2::ehrbase.org::1"}
	if _, err := MarshalFlat(comp, wt); !errors.Is(err, ErrUnsupportedDatatype) {
		t.Errorf("MarshalFlat with a mis-spelled HIER_OBJECT_ID err = %v, want ErrUnsupportedDatatype", err)
	}
}

// TestRMAttrMalformedVersionIDRefusedOnEncode — REQ-140. An
// OBJECT_VERSION_ID whose value rm.ParseObjectVersionID refuses would decode
// as a HIER_OBJECT_ID, so encode refuses it, and its error says the value is
// not a well-formed version id rather than calling it another subtype's form.
func TestRMAttrMalformedVersionIDRefusedOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	for name, value := range map[string]string{
		"creating system id with a space": "6e3a9506-b81c-4d74-a37f-1464fb7106b2::cdr example::1",
		"version tree id with a zero pad": "6e3a9506-b81c-4d74-a37f-1464fb7106b2::ehrbase.org::01",
	} {
		t.Run(name, func(t *testing.T) {
			comp := decodeRMAttr(t, wt, rmattrBody(nil))
			comp.UID = &rm.ObjectVersionID{Value: value}
			_, err := MarshalFlat(comp, wt)
			if !errors.Is(err, ErrUnsupportedDatatype) {
				t.Fatalf("MarshalFlat err = %v, want ErrUnsupportedDatatype", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, "not a well-formed object_id::creating_system_id::version_tree_id") {
				t.Errorf("err = %q, want it to say the value is not a well-formed version id", msg)
			}
			if strings.Contains(msg, "lexical form of") {
				t.Errorf("err = %q calls a malformed version id another subtype's lexical form", msg)
			}
		})
	}
}

// --- _link:N ------------------------------------------------------------

// TestRMAttrLinkRoundTrip — REQ-140. `_link:N` carries `|meaning`, `|type`
// and `|target`; the list round-trips in order.
func TestRMAttrLinkRoundTrip(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := assertRMAttrRoundTrip(t, wt, map[string]any{
		rmattrRoot + "/_link:0|meaning": "problem related note",
		rmattrRoot + "/_link:0|type":    "problem",
		rmattrRoot + "/_link:0|target":  "ehr://ehr.network/347a5490-55ee-4da9-b91a-9bba710f730e",
		rmattrRoot + "/_link:1|meaning": "follow-up to",
		rmattrRoot + "/_link:1|type":    "issue",
		rmattrRoot + "/_link:1|target":  "ehr://ehr.network/2",
	})
	if len(comp.Links) != 2 {
		t.Fatalf("links = %d, want 2", len(comp.Links))
	}
	if got := comp.Links[0].Meaning.GetValue(); got != "problem related note" {
		t.Errorf("links[0].meaning = %q", got)
	}
	if got := comp.Links[1].Target.Value; got != "ehr://ehr.network/2" {
		t.Errorf("links[1].target = %q", got)
	}
}

// TestRMAttrLinkDecoratedMeaningRefusedOnEncode — REQ-140. `|meaning` /
// `|type` are plain strings and LINK has no `|raw` carrier, so a coded or
// decorated DV_TEXT cannot be narrowed to its rubric silently.
func TestRMAttrLinkDecoratedMeaningRefusedOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	formatting := "markdown"
	for name, meaning := range map[string]rm.DVTextLike{
		"coded": &rm.DVCodedText{
			Value:        "problem related note",
			DefiningCode: rm.CodePhrase{CodeString: "1", TerminologyID: rm.TerminologyID{Value: "local"}},
		},
		"formatted": &rm.DVText{Value: "problem related note", Formatting: &formatting},
	} {
		t.Run(name, func(t *testing.T) {
			comp := decodeRMAttr(t, wt, rmattrBody(nil))
			comp.Links = []rm.Link{{
				Meaning: meaning,
				Type:    &rm.DVText{Value: "problem"},
				Target:  rm.DVEHRURI{DVURI: rm.DVURI{Value: "ehr://ehr.network/1"}},
			}}
			if _, err := MarshalFlat(comp, wt); !errors.Is(err, ErrUnsupportedDatatype) {
				t.Errorf("MarshalFlat err = %v, want ErrUnsupportedDatatype", err)
			}
		})
	}
}

// --- _work_flow_id / _guideline_id --------------------------------------

// TestRMAttrObjectRefRoundTrip — REQ-140. `_work_flow_id` and `_guideline_id`
// carry an OBJECT_REF as `|id`, `|id_scheme`, `|namespace`, `|type` — the
// corpus's spelling, verified against
// `ehrbase_conformance_{action,evaluation,instruction,observation}`. Note
// `|namespace`, not the party grammar's `|id_namespace`.
func TestRMAttrObjectRefRoundTrip(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := assertRMAttrRoundTrip(t, wt, map[string]any{
		rmattrObs + "/_work_flow_id|id":        "335645",
		rmattrObs + "/_work_flow_id|id_scheme": "HOSPITAL-NS",
		rmattrObs + "/_work_flow_id|namespace": "HOSPITAL-NS",
		rmattrObs + "/_work_flow_id|type":      "WORKFLOW",
		rmattrObs + "/_guideline_id|id":        "3445",
		rmattrObs + "/_guideline_id|id_scheme": "HOSPITAL-NS",
		rmattrObs + "/_guideline_id|namespace": "HOSPITAL-NS",
		rmattrObs + "/_guideline_id|type":      "GUIDELINE",
	})
	obs := firstObservation(t, comp)
	ref, ok := obs.WorkflowID.(*rm.ObjectRef)
	if !ok {
		t.Fatalf("workflow_id = %T, want *rm.ObjectRef", obs.WorkflowID)
	}
	// |id_scheme is the OBJECT_ID discriminator: with it the id is a GENERIC_ID
	// carrying that scheme.
	gid, ok := ref.ID.(*rm.GenericID)
	if !ok {
		t.Fatalf("workflow_id.id = %T, want *rm.GenericID (|id_scheme present)", ref.ID)
	}
	if gid.Value != "335645" || gid.Scheme != "HOSPITAL-NS" {
		t.Errorf("workflow_id.id = %+v", *gid)
	}
	if ref.Namespace != "HOSPITAL-NS" || ref.Type != "WORKFLOW" {
		t.Errorf("workflow_id namespace/type = %q/%q", ref.Namespace, ref.Type)
	}
}

// TestRMAttrObjectRefWithoutScheme — REQ-140. Without `|id_scheme` the
// OBJECT_ID is a HIER_OBJECT_ID: it is the scheme-less subtype the round-trip
// can name unambiguously, and encode emits no `|id_scheme` for it.
func TestRMAttrObjectRefWithoutScheme(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := assertRMAttrRoundTrip(t, wt, map[string]any{
		rmattrObs + "/_work_flow_id|id":        "335645",
		rmattrObs + "/_work_flow_id|namespace": "local",
		rmattrObs + "/_work_flow_id|type":      "WORKFLOW",
	})
	obs := firstObservation(t, comp)
	ref, ok := obs.WorkflowID.(*rm.ObjectRef)
	if !ok {
		t.Fatalf("workflow_id = %T, want *rm.ObjectRef", obs.WorkflowID)
	}
	if _, ok := ref.ID.(*rm.HierObjectID); !ok {
		t.Fatalf("workflow_id.id = %T, want *rm.HierObjectID (no |id_scheme)", ref.ID)
	}
}

// TestRMAttrGuidelineIDNotOnAdminEntry — REQ-140 / REQ-170. The grammar is typed
// by the owning RM class, and `guideline_id` is declared on CARE_ENTRY:
// ADMIN_ENTRY is an ENTRY but not a CARE_ENTRY, so it carries `_work_flow_id` and
// no `_guideline_id`, which is unmatched content there. The corpus agrees —
// `ehrbase_conformance_admin_entry` writes exactly that pair of presences.
func TestRMAttrGuidelineIDNotOnAdminEntry(t *testing.T) {
	wt, _ := conformanceWT(t)
	const adminEntry = rmattrSection + "/conformance_admin_entry"
	guideline := map[string]any{
		adminEntry + "/_guideline_id|id":        "3445",
		adminEntry + "/_guideline_id|namespace": "local",
		adminEntry + "/_guideline_id|type":      "GUIDELINE",
	}
	assertUnmatched(t, wt, rmattrBody(guideline), slices.Sorted(maps.Keys(guideline))...)
	// …while `_work_flow_id` is admitted on the same owner.
	assertRMAttrRoundTrip(t, wt, map[string]any{
		adminEntry + "/_work_flow_id|id":        "335645",
		adminEntry + "/_work_flow_id|namespace": "local",
		adminEntry + "/_work_flow_id|type":      "WORKFLOW",
	})
}

// TestRMAttrObjectRefRefusedOnNonEntry — REQ-140 / REQ-170. A SECTION, CLUSTER
// or collapsed ELEMENT declares neither attribute, so both families are
// unmatched content there: ignored by default, ErrUnknownPath under strict.
func TestRMAttrObjectRefRefusedOnNonEntry(t *testing.T) {
	wt, _ := conformanceWT(t)
	for _, owner := range []string{rmattrRoot, rmattrSection, rmattrElement} {
		for _, family := range []string{"_work_flow_id", "_guideline_id"} {
			t.Run(owner+family, func(t *testing.T) {
				keys := map[string]any{
					owner + "/" + family + "|id":        "1",
					owner + "/" + family + "|namespace": "local",
					owner + "/" + family + "|type":      "ANY",
				}
				assertUnmatched(t, wt, rmattrBody(keys), slices.Sorted(maps.Keys(keys))...)
			})
		}
	}
}

// TestRMAttrObjectRefUnexpressibleIDRefusedOnEncode — REQ-140. Only GENERIC_ID
// (with `|id_scheme`) and HIER_OBJECT_ID (without) are distinguishable in this
// suffix set; every other OBJECT_ID subtype is scheme-less and would come back
// as a HIER_OBJECT_ID, so encode refuses rather than retyping.
func TestRMAttrObjectRefUnexpressibleIDRefusedOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := decodeRMAttr(t, wt, rmattrBody(nil))
	obs := firstObservation(t, comp)
	obs.WorkflowID = &rm.ObjectRef{
		ID:        rm.ObjectVersionID{Value: "6e3a9506-b81c-4d74-a37f-1464fb7106b2::ehrbase.org::1"},
		Namespace: "local", Type: "WORKFLOW",
	}
	if _, err := MarshalFlat(comp, wt); !errors.Is(err, ErrUnsupportedDatatype) {
		t.Errorf("MarshalFlat with an OBJECT_VERSION_ID reference err = %v, want ErrUnsupportedDatatype", err)
	}
}

// firstObservation digs out the corpus template's conformance_observation.
func firstObservation(t *testing.T, comp *rm.Composition) *rm.Observation {
	t.Helper()
	sec, ok := comp.Content[0].(*rm.Section)
	if !ok {
		t.Fatalf("content[0] = %T, want *rm.Section", comp.Content[0])
	}
	for _, item := range sec.Items {
		if obs, ok := item.(*rm.Observation); ok {
			return obs
		}
	}
	t.Fatal("no OBSERVATION found under the section")
	return nil
}

// --- context/_end_time, context/_location -------------------------------

// eventContextUnderscoreBody is the underscore spelling of EVENT_CONTEXT's
// end_time and location, and eventContextCtxKeys the ctx/ spelling encode
// writes for each.
var (
	eventContextUnderscoreBody = map[string]any{
		rmattrRoot + "/context/_end_time": "2021-12-21T15:19:31.649613+01:00",
		rmattrRoot + "/context/_location": "microbiology lab 2",
	}
	eventContextCtxKeys = map[string]string{
		rmattrRoot + "/context/_end_time": "ctx/end_time",
		rmattrRoot + "/context/_location": "ctx/location",
	}
)

// TestRMAttrEventContextRoundTrip — REQ-140, REQ-053 / ADR 0015. Decode reads
// the EVENT_CONTEXT optionals in the underscore grammar under the real
// `context` segment: `_end_time` is a bare DV_DATE_TIME value, `_location` a
// bare String. Encode writes both back in their ctx/ forms, ctx/end_time and
// ctx/location, and not under `context`.
func TestRMAttrEventContextRoundTrip(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := decodeRMAttr(t, wt, rmattrBody(eventContextUnderscoreBody))
	if comp.Context == nil {
		t.Fatal("no EVENT_CONTEXT decoded")
	}
	if comp.Context.EndTime == nil || comp.Context.EndTime.Value != "2021-12-21T15:19:31.649613+01:00" {
		t.Errorf("end_time = %+v", comp.Context.EndTime)
	}
	if comp.Context.Location == nil || *comp.Context.Location != "microbiology lab 2" {
		t.Errorf("location = %v", comp.Context.Location)
	}
	assertEventContextReencodedAsCtx(t, reencodeRMAttr(t, wt, comp))
}

// assertEventContextReencodedAsCtx fails the test unless got, a re-encode of
// [eventContextUnderscoreBody], carries each value at its ctx/ key and not
// at its underscore key.
func assertEventContextReencodedAsCtx(t *testing.T, got map[string]any) {
	t.Helper()
	for _, k := range slices.Sorted(maps.Keys(eventContextUnderscoreBody)) {
		ctxKey := eventContextCtxKeys[k]
		if got[ctxKey] != eventContextUnderscoreBody[k] {
			t.Errorf("re-encode of %q = %#v, want %#v", ctxKey, got[ctxKey], eventContextUnderscoreBody[k])
		}
		if v, has := got[k]; has {
			t.Errorf("re-encode wrote %q = %#v, want the field in %s alone", k, v, ctxKey)
		}
	}
}

// TestRMAttrEventContextWithoutTemplateNode — REQ-140 / ADR 0015. The
// EVENT_CONTEXT optionals are RM-optional attributes a template need not
// constrain, so `<root>/context/_*` must resolve its owner whether or not the
// Web Template carries a `context` node. The corpus template does; this pins
// the other half by stripping it.
func TestRMAttrEventContextWithoutTemplateNode(t *testing.T) {
	wt, _ := conformanceWT(t)
	stripped := *wt
	tree := *wt.Tree
	tree.Children = nil
	for _, ch := range wt.Tree.Children {
		if ch.ID == "context" {
			continue
		}
		tree.Children = append(tree.Children, ch)
	}
	if len(tree.Children) == len(wt.Tree.Children) {
		t.Fatal("corpus template has no `context` node any more — fixture changed?")
	}
	stripped.Tree = &tree

	comp := decodeRMAttr(t, &stripped, rmattrBody(eventContextUnderscoreBody))
	if comp.Context == nil || comp.Context.Location == nil {
		t.Fatalf("EVENT_CONTEXT not rebuilt without a template `context` node: %+v", comp.Context)
	}
	assertEventContextReencodedAsCtx(t, reencodeRMAttr(t, &stripped, comp))
}

// TestRMAttrEndTimeDecoratedRefusedOnEncode — REQ-140. `_end_time` is a bare
// value with no `|raw` carrier anywhere in the family grammar, so a decorated
// DV_DATE_TIME is a typed error rather than a narrowed emit.
func TestRMAttrEndTimeDecoratedRefusedOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	comp := decodeRMAttr(t, wt, rmattrBody(nil))
	if comp.Context == nil {
		t.Fatal("fixture: no EVENT_CONTEXT")
	}
	status := "~"
	comp.Context.EndTime = &rm.DVDateTime{Value: "2021-12-21T15:19:31+01:00", MagnitudeStatus: &status}
	if _, err := MarshalFlat(comp, wt); !errors.Is(err, ErrUnsupportedDatatype) {
		t.Errorf("MarshalFlat with a decorated end_time err = %v, want ErrUnsupportedDatatype", err)
	}
}

// --- router: refusals ---------------------------------------------------

// TestRMAttrFamiliesNamingNothingAreUnmatched — REQ-140 / REQ-170. A family
// that names nothing at its owner — `_instruction_details` where the owner is
// no ACTION, `_wf_definition` where it is no INSTRUCTION, `_identifier` (not a
// router family at all), a typo — is unmatched content: ignored by default,
// ErrUnknownPath under strict. The refusal names the family prefix, which is
// what the PROBE-086 census scopes its exclusions by. The
// `_instruction_details` an ACTION declares and the `_wf_definition` an
// INSTRUCTION declares are carried, and their refusals are in
// instruction_details_test.go and wf_definition_test.go.
func TestRMAttrFamiliesNamingNothingAreUnmatched(t *testing.T) {
	wt, _ := conformanceWT(t)
	for _, tc := range []struct {
		key  string
		want error
	}{
		// A SECTION declares no instruction_details: the family names nothing
		// here.
		{rmattrSection + "/_instruction_details|activity_id", errUnmatched},
		// `_identifier` is not a router family at all: every position that
		// reaches a party reaches its identifier list through the party grammar
		// (rmattr_party.go), so an ENTRY owner is a path that names no family.
		{rmattrObs + "/_identifier:0|id", errUnmatched},
		// A SECTION declares no wf_definition: the family names nothing here.
		{rmattrSection + "/_wf_definition|value", errUnmatched},
		// Not a family at all: a typo must not be mistaken for one.
		{rmattrRoot + "/_nonsense", errUnmatched},
	} {
		t.Run(tc.key, func(t *testing.T) {
			keys := map[string]any{tc.key: "x"}
			err := refusalLegs(t, wt, rmattrBody(keys), keys, tc.want)
			if !errors.Is(err, ErrUnknownPath) {
				t.Fatalf("err = %v, want ErrUnknownPath", err)
			}
			// The message must name the family prefix so the census can scope
			// the exclusion to it (SKIPPED.md § How the exclusion list is
			// produced).
			prefix, _, _ := strings.Cut(tc.key, "|")
			prefix, _, _ = strings.Cut(prefix, "/_")
			if !strings.Contains(err.Error(), prefix) {
				t.Errorf("err = %v, want it to name %q", err, prefix)
			}
		})
	}
}

// TestRMAttrBothDirectionRefusalsOnEncode — REQ-140. wire.md lists two
// attributes as refused in both directions: PARTICIPATION `time` and
// FEEDER_AUDIT_DETAILS `other_details`. Decode refuses their keys (the party
// and feeder-audit tests). Encode must refuse a populated one too, with a typed
// error naming the owner's FLAT path and the attribute but never the value or a
// requirement id, and must stay silent when the attribute is absent. INSTRUCTION
// `wf_definition` and ACTION `instruction_details` were the third and fourth
// until each gained its carrier: [TestRMAttrWfDefinitionWrittenOnEncode] and
// the instruction details tests in instruction_details_test.go pin what encode
// writes for them now.
func TestRMAttrBothDirectionRefusalsOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	const secret = "do-not-echo-this-value"
	body := rmattrBody(map[string]any{
		rmattrAction + "/dv_text": "action text",
	})
	for _, tc := range []struct {
		name string
		// key is the owner's FLAT path and the attribute, as the refusal names it.
		key string
		set func(t *testing.T, c *rm.Composition, populated bool)
	}{
		{
			name: "PARTICIPATION time",
			key:  rmattrContext + "/_participation:0|time",
			set: func(_ *testing.T, c *rm.Composition, populated bool) {
				p := rm.Participation{Function: rm.DVText{Value: "requester"}, Performer: rm.PartySelf{}}
				if populated {
					p.Time = &rm.DVInterval[rm.DVDateTime]{Lower: rm.DVDateTime{Value: secret}}
				}
				c.Context.Participations = []rm.Participation{p}
			},
		},
		{
			name: "FEEDER_AUDIT_DETAILS other_details",
			key:  rmattrObs + "/_feeder_audit/originating_system_audit/other_details",
			set: func(t *testing.T, c *rm.Composition, populated bool) {
				d := rm.FeederAuditDetails{SystemID: "orig"}
				if populated {
					d.OtherDetails = &rm.ItemTree{ArchetypeNodeID: "at0001", Name: &rm.DVText{Value: secret}}
				}
				firstObservation(t, c).FeederAudit = &rm.FeederAudit{OriginatingSystemAudit: d}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			absent := decodeRMAttr(t, wt, body)
			tc.set(t, absent, false)
			if _, err := MarshalFlat(absent, wt); err != nil {
				t.Fatalf("MarshalFlat with %s absent: %v, want no error", tc.name, err)
			}

			populated := decodeRMAttr(t, wt, body)
			tc.set(t, populated, true)
			_, err := MarshalFlat(populated, wt)
			if !errors.Is(err, ErrUnsupportedDatatype) {
				t.Fatalf("MarshalFlat with %s populated: err = %v, want ErrUnsupportedDatatype", tc.name, err)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Errorf("err = %v, want it to name %q", err, tc.key)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("err = %v carries the attribute's value", err)
			}
			if strings.Contains(err.Error(), "REQ-") {
				t.Errorf("err = %v names a requirement id", err)
			}
		})
	}
}

// TestRMAttrWfDefinitionWrittenOnEncode — REQ-140, replacing the INSTRUCTION
// `wf_definition` row the both-direction refusal table held while the family
// was deferred. A populated wf_definition on a composition the decode did not
// build is written as `_wf_definition|value` + `|formalism`, the corpus
// spelling, and an absent one writes no `_wf_definition` key.
func TestRMAttrWfDefinitionWrittenOnEncode(t *testing.T) {
	wt, _ := conformanceWT(t)
	instruction := rmattrSection + "/conformance_instruction"
	body := rmattrBody(map[string]any{instruction + "/narrative": "instruction narrative"})

	absent := decodeRMAttr(t, wt, body)
	firstInstruction(t, absent).WfDefinition = nil
	for key := range reencodeRMAttr(t, wt, absent) {
		if strings.Contains(key, "/_wf_definition") {
			t.Errorf("MarshalFlat with wf_definition absent wrote %q", key)
		}
	}

	populated := decodeRMAttr(t, wt, body)
	firstInstruction(t, populated).WfDefinition = &rm.DVParsable{Value: "wf_definition", Formalism: "formalism"}
	got := reencodeRMAttr(t, wt, populated)
	for key, want := range map[string]any{
		instruction + "/_wf_definition|value":     "wf_definition",
		instruction + "/_wf_definition|formalism": "formalism",
	} {
		if got[key] != want {
			t.Errorf("MarshalFlat wrote %q = %#v, want %#v", key, got[key], want)
		}
	}
}

// firstInstruction digs out the corpus template's conformance_instruction.
func firstInstruction(t *testing.T, comp *rm.Composition) *rm.Instruction {
	t.Helper()
	sec, ok := comp.Content[0].(*rm.Section)
	if !ok {
		t.Fatalf("content[0] = %T, want *rm.Section", comp.Content[0])
	}
	for _, item := range sec.Items {
		if i, ok := item.(*rm.Instruction); ok {
			return i
		}
	}
	t.Fatal("no INSTRUCTION found under the section")
	return nil
}

// TestRMAttrUnknownSuffixRefused — REQ-140 / REQ-170. A recognised family
// carrying an unrecognised suffix is unmatched content: the family decodes
// without it by default, and under strict the decode is refused with
// ErrUnknownPath naming the offending FLAT key.
func TestRMAttrUnknownSuffixRefused(t *testing.T) {
	wt, _ := conformanceWT(t)
	key := rmattrRoot + "/_link:0|typo"
	err := unmatchedStrictErr(t, wt, rmattrBody(map[string]any{
		rmattrRoot + "/_link:0|meaning": "m",
		rmattrRoot + "/_link:0|type":    "t",
		rmattrRoot + "/_link:0|target":  "ehr://x",
		key:                             "boom",
	}), key)
	if !strings.Contains(err.Error(), key) {
		t.Errorf("err = %v, want it to name %q", err, key)
	}
}

// TestRMAttrMissingMandatorySuffixRefused — REQ-140. LINK's three attributes
// are RM-mandatory; a half-spelled link must not decode to a coerced empty
// string.
func TestRMAttrMissingMandatorySuffixRefused(t *testing.T) {
	wt, _ := conformanceWT(t)
	// A missing required suffix is malformed matched content: refused in every
	// mode (REQ-170).
	err := refusedInEveryMode(t, wt, rmattrBody(map[string]any{
		rmattrRoot + "/_link:0|meaning": "m",
	}))
	if !errors.Is(err, ErrUnsupportedDatatype) {
		t.Fatalf("err = %v, want ErrUnsupportedDatatype", err)
	}
}

// TestRMAttrIndexRules — REQ-140. `_family:N` obeys the same `:index` rules
// every other FLAT segment does: canonical spelling, no sparse gaps, and the
// repeat bound. A scalar family admits `:0` — the OPT-free FLAT ↔ STRUCTURED
// interconversion normalises every segment to an explicit index — but nothing
// higher.
func TestRMAttrIndexRules(t *testing.T) {
	wt, _ := conformanceWT(t)
	link := func(idx string) map[string]any {
		p := rmattrRoot + "/_link" + idx
		return map[string]any{
			p + "|meaning": "m", p + "|type": "t", p + "|target": "ehr://x",
		}
	}
	for name, tc := range map[string]struct {
		extra map[string]any
		ok    bool
	}{
		"link:0 alone":            {link(":0"), true},
		"link with no index":      {link(""), true},
		"link:1 without link:0":   {link(":1"), false},
		"link:0 beside bare link": {mergeRMAttr(link(":0"), link("")), false},
		"link:-1":                 {link(":-1"), false},
		"link:00":                 {link(":00"), false},
		"link:10001":              {link(":10001"), false},
		"uid:0":                   {map[string]any{rmattrRoot + "/_uid:0": "abc"}, true},
		"uid:1":                   {map[string]any{rmattrRoot + "/_uid:1": "abc"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			body := rmattrBody(tc.extra)
			if tc.ok {
				decodeRMAttr(t, wt, body)
				return
			}
			if err := decodeRMAttrErr(t, wt, body); !errors.Is(err, ErrUnknownPath) {
				t.Errorf("err = %v, want ErrUnknownPath", err)
			}
		})
	}
}

func mergeRMAttr(maps_ ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, m := range maps_ {
		maps.Copy(out, m)
	}
	return out
}

// TestRMAttrOwnerKindRefused — REQ-140 / REQ-170. The grammar is typed by the
// owning RM class: a family the owner's RM class does not declare is unmatched
// content, as an unknown family is — ignored by default, ErrUnknownPath under
// strict.
//
//   - ISM_TRANSITION and EVENT_CONTEXT are not LOCATABLEs, so neither has a
//     `_uid` or `_link`;
//   - a childless leaf whose canonical path does not end in `/value` hides no
//     collapsed ELEMENT — COMPOSITION `category`, an ENTRY `language`, an
//     ACTIVITY `timing` — so there is no LOCATABLE for the family to own.
func TestRMAttrOwnerKindRefused(t *testing.T) {
	wt, _ := conformanceWT(t)
	for _, key := range []string{
		rmattrAction + "/transition/_uid",
		rmattrRoot + "/context/_uid",
		rmattrRoot + "/context/_link:0|meaning",
		rmattrRoot + "/category/_uid",
		rmattrObs + "/language/_uid",
		rmattrSection + "/conformance_instruction/current_activity/timing/_uid",
	} {
		t.Run(key, func(t *testing.T) {
			assertUnmatched(t, wt, rmattrBody(map[string]any{key: "x"}), key)
		})
	}
}
