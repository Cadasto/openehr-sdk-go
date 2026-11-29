package validation_test

// limits_issues_test.go: REQ-171 § Surface, § Cycles and limits, § Trials and
// § Coverage — the cap on the issues a call keeps, Limits.Issues. A capped
// call keeps exactly the first issues a call with no cap reports, counts the
// rest in Result.Omitted, and returns the OK and the Coverage a call with no
// cap returns, whatever the walk withdraws after it reported an issue. Past
// the cap the walk writes no path for an issue, so what a call allocates
// grows with the cap, not with the issues the document holds.

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/validation"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// capCall is one validation call the cap tests run under several limits:
// run validates a fresh copy of its document with v.
type capCall struct {
	name string
	run  func(v *validation.Validator) validation.Result
}

// valueCall returns a capCall that validates root, a value built in Go,
// against c, nil for the Reference Model rules alone, with opts.
func valueCall(name string, root any, c *templatecompile.Compiled, opts ...validation.ValidateOption) capCall {
	return capCall{name: name, run: func(v *validation.Validator) validation.Result { return v.Validate(root, c, opts...) }}
}

// jsonCall returns a capCall that decodes body into a fresh root from
// factory and validates it against c in one call, so the members body leaves
// out are read as absent.
func jsonCall(name string, body []byte, factory func() any, c *templatecompile.Compiled) capCall {
	return capCall{name: name, run: func(v *validation.Validator) validation.Result { return v.ValidateJSON(body, factory(), c) }}
}

// mutate plants defects in the JSON tree v, drawn from r, and returns the
// tree: at a member or an item, with a small chance each, it blanks a string,
// drops the member, empties a list, changes an archetype_node_id, repeats a
// list's first item or makes a number negative. The member _type is left as
// it is, so the document still decodes into the classes it names.
func mutate(v any, r *rand.Rand) any {
	switch x := v.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(x)) {
			if key == "_type" {
				continue
			}
			if r.IntN(100) >= 12 {
				x[key] = mutate(x[key], r)
				continue
			}
			switch val := x[key].(type) {
			case string:
				if key == "archetype_node_id" {
					x[key] = "at9999"
				} else {
					x[key] = ""
				}
			case float64:
				x[key] = -7.0
			case []any:
				if len(val) > 0 && r.IntN(2) == 0 {
					x[key] = append(val, deepCopy(val[0]))
				} else {
					x[key] = []any{}
				}
			default:
				delete(x, key)
			}
		}
	case []any:
		for i := range x {
			x[i] = mutate(x[i], r)
		}
	}
	return v
}

// deepCopy returns a copy of the JSON tree v that shares nothing with it.
func deepCopy(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // a tree parsed from JSON always encodes again
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// corpusCapCalls returns, for each corpus document a factory decodes, a call
// with the Reference Model rules alone, and for each composition whose
// template the corpus holds, calls against that template: on the document
// as it is and on mutated copies of it, decoded and validated in one call.
func corpusCapCalls(t *testing.T) []capCall {
	t.Helper()
	rels, err := fixtures.ListCompositionJSON()
	if err != nil {
		t.Fatalf("ListCompositionJSON: %v", err)
	}
	var calls []capCall
	for _, rel := range rels {
		factory, ok := fixtures.FactoryForJSONRel(rel)
		if !ok {
			continue
		}
		body, err := os.ReadFile(fixtures.ResolveCompositionJSON(rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel.Rel, err)
		}
		calls = append(calls, jsonCall(rel.Rel+", RM rules alone", body, factory, nil))
		if rel.Kind != "compositions" {
			continue
		}
		c, ok := compileCorpusTemplate(t, rel.Template)
		if !ok {
			continue
		}
		calls = append(calls, jsonCall(rel.Rel, body, factory, c))
		r := rand.New(rand.NewPCG(uint64(len(rel.Rel)), 528))
		for i := range 3 {
			var doc any
			if err := json.Unmarshal(body, &doc); err != nil {
				t.Fatalf("parse %s: %v", rel.Rel, err)
			}
			mutated, err := json.Marshal(mutate(doc, r))
			if err != nil {
				t.Fatalf("encode mutated %s: %v", rel.Rel, err)
			}
			calls = append(calls, jsonCall(fmt.Sprintf("%s, mutated %d", rel.Rel, i), mutated, factory, c))
		}
	}
	return calls
}

// trialCapCalls returns calls whose values a binding trial walks: a
// transition and a quantity under two alternatives that neither matches,
// whose first trial is set aside and recorded again, and compositions whose
// items rank alike under two children and validate under neither, so their
// trials are withdrawn, with a blank name in each item to report inside the
// trials, and a CLUSTER whose ELEMENTs rank alike under two children whose
// values bind among two alternatives, one ELEMENT's value validating under
// the second and one value held by two ELEMENTs, so a verdict a trial
// decided binds it the second time. Two more open with an issue at their
// root, so that a small cap leaves out what a trial finds: a quantity that
// fails the first alternative and validates under the second, and a CLUSTER
// of blank names whose ELEMENTs a visit limit stops inside a trial. Two more
// hold, inside each trial, the judgement of a quantity a part of which is
// absent: a quantity with no units under two alternatives, and a CLUSTER of
// blank names whose ELEMENTs, ranked under two children with two
// alternatives each, hold quantities in other units with no magnitude and
// one with no units.
func trialCapCalls(t *testing.T) []capCall {
	t.Helper()
	items := func(n int) *rm.Composition {
		comp := reusedComposition(slices.Repeat([]string{""}, n)...)
		for _, item := range comp.Content {
			item.(*rm.Observation).Language.CodeString = "no-such-language"
		}
		return comp
	}
	children := reusedArchetypeOPTWith(reusedObservationWithData(t, "", 0, "at0099"), reusedObservationWithData(t, "", 0, "at0098"))
	ranked := mustCompileSyntheticOPT(t, children)
	alternatives := quantityIn("kg") + quantityIn("[lb_av]")
	shared := &rm.DVQuantity{Magnitude: 2000, Units: "g"}
	var elements []rm.Item
	for _, q := range []*rm.DVQuantity{{Magnitude: 80, Units: "[lb_av]"}, shared, {Magnitude: 80, Units: "kg"}, shared, {Magnitude: 5, Units: "g"}} {
		elements = append(elements, &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: ""}, Value: q})
	}
	quantities := &rm.Cluster{
		ArchetypeNodeID:  "openEHR-EHR-CLUSTER.items.v1",
		Name:             rm.DVText{Value: "cluster"},
		ArchetypeDetails: archetypeDetails("openEHR-EHR-CLUSTER.items.v1"),
		Items:            elements,
	}
	other := quantityElement(80, "[lb_av]")
	other.ArchetypeNodeID = "openEHR-EHR-ELEMENT.other.v1"
	other.ArchetypeDetails = archetypeDetails("openEHR-EHR-ELEMENT.other.v1")
	var blank []rm.Item
	for _, q := range []*rm.DVQuantity{{Magnitude: 80, Units: "kg"}, {Magnitude: 5, Units: "g"}, {Magnitude: 2000, Units: "g"}} {
		blank = append(blank, &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: ""}, Value: q})
	}
	blankCluster := &rm.Cluster{
		ArchetypeNodeID:  "openEHR-EHR-CLUSTER.other.v1",
		Name:             rm.DVText{Value: ""},
		ArchetypeDetails: archetypeDetails("openEHR-EHR-CLUSTER.other.v1"),
		Items:            blank,
	}
	noUnits := quantityElement(80, "")
	noUnits.ArchetypeNodeID = "openEHR-EHR-ELEMENT.other.v1"
	noUnits.ArchetypeDetails = archetypeDetails("openEHR-EHR-ELEMENT.other.v1")
	var held []rm.Item
	for _, q := range []*rm.DVQuantity{{Magnitude: 80, Units: "g"}, {Magnitude: 5}, {Magnitude: 2000, Units: "g"}} {
		held = append(held, &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: ""}, Value: q})
	}
	heldCluster := &rm.Cluster{
		ArchetypeNodeID:  "openEHR-EHR-CLUSTER.other.v1",
		Name:             rm.DVText{Value: ""},
		ArchetypeDetails: archetypeDetails("openEHR-EHR-CLUSTER.other.v1"),
		Items:            held,
	}
	return []capCall{
		valueCall("quantity with no units under two alternatives, in an element of another archetype", noUnits, mustCompileInline(t, elementValueOPT(quantityIn("kg"), quantityIn("[lb_av]")))),
		valueCall("quantities with no magnitude or no units in a cluster of another archetype, elements ranked under two children with two alternatives each", heldCluster, mustCompileInline(t, clusterItemsOPT(alternatives, alternatives)), validation.WithMissing([]string{"/items/0/value/magnitude", "/items/2/value/magnitude"})),
		valueCall("elements ranked under two children, each with two alternatives, one value shared", quantities, mustCompileInline(t, clusterItemsOPT(alternatives, alternatives))),
		valueCall("transition under two alternatives", transitionAction("530", "at0006"), mustCompileInline(t, actionTransitionsOPT(initialTransition, completedTransition))),
		valueCall("quantity under two alternatives", quantityElement(2000, "g"), mustCompileInline(t, elementValueOPT(quantityIn("kg"), quantityIn("[lb_av]")))),
		valueCall("quantity validating under the second alternative, in an element of another archetype", other, mustCompileInline(t, elementValueOPT(quantityIn("kg"), quantityIn("[lb_av]")))),
		valueCall("blank names in a cluster of another archetype, elements ranked under two children with two alternatives each", blankCluster, mustCompileInline(t, clusterItemsOPT(alternatives, alternatives))),
		valueCall("one item ranked under two children", items(1), ranked),
		valueCall("three items ranked under two children", items(3), ranked),
	}
}

// caseCapCalls returns the documents of the engine's template cases: content
// the template refuses with a breach inside it that a node's rule reads, a
// node the template requires and the instance lacks, empty containers the
// template and the RM rules both report, RM-mandatory attributes, a class
// outside the template, findings under several attributes, and an ordinal
// whose two absent parts a primitive constraint reads, which the walk holds
// its judgement of until it has visited them, a CLUSTER of quantities in
// units the template does not admit whose first magnitude is absent, so the
// judgement it holds there counts among the issues the cap reads before the
// issues reported after it, an ordinal outside its list whose symbol has no
// code string and whose symbol's term mapping has a purpose outside its
// group and no defining code, so that the walk withdraws that finding while
// it holds its judgement of the ordinal, and a HISTORY of another
// archetype with no events and no summary, where the template requires the
// summary, so the walk withdraws the Events_valid the RM rules report.
func caseCapCalls(t *testing.T) []capCall {
	t.Helper()
	var calls []capCall
	for _, tc := range refusedContentCases(t) {
		calls = append(calls, valueCall("refused: "+tc.name, tc.root, tc.c))
	}
	for _, tc := range missingNodeCases(t) {
		calls = append(calls, valueCall("missing node: "+tc.name, tc.root, tc.c))
	}
	for _, tc := range emptyContainerCases(t) {
		calls = append(calls, valueCall("empty container: "+tc.name, tc.root, tc.c))
	}
	for _, tc := range rmMandatoryCases(t) {
		calls = append(calls, valueCall("RM mandatory: "+tc.name, tc.root, tc.c))
	}
	for _, tc := range foreignClassCases(t) {
		calls = append(calls, valueCall("foreign class: "+tc.name, tc.root, tc.c))
	}
	for _, tc := range attributeOrderCases(t) {
		calls = append(calls, valueCall("attribute order: "+tc.name, tc.root, tc.c))
	}
	ordinal := &rm.DVOrdinal{Value: 1, Symbol: codedAs("local", "")}
	ordinal.Symbol.DefiningCode.PreferredTerm = new("mild")
	calls = append(calls, valueCall("ordinal with two absent parts", valueElement(ordinal), mustCompileInline(t, elementValueOPT(ordinalChild)), validation.WithMissing([]string{"/value/value"})))
	var grams []rm.Item
	for range 3 {
		grams = append(grams, &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "weight"}, Value: &rm.DVQuantity{Magnitude: 80, Units: "g"}})
	}
	gramsCluster := &rm.Cluster{
		ArchetypeNodeID:  "openEHR-EHR-CLUSTER.items.v1",
		Name:             rm.DVText{Value: "cluster"},
		ArchetypeDetails: archetypeDetails("openEHR-EHR-CLUSTER.items.v1"),
		Items:            grams,
	}
	calls = append(calls, valueCall("quantities in other units, the first one's magnitude absent, so the walk holds its judgement before the issues after it", gramsCluster, mustCompileInline(t, clusterItemsOPT(quantityIn("kg"))), validation.WithMissing([]string{"/items/0/value/magnitude"})))
	mapped := &rm.DVOrdinal{Value: 7, Symbol: codedAs("local", "")}
	mapped.Symbol.Mappings = []rm.TermMapping{{
		Match:   "=",
		Purpose: &rm.DVCodedText{Value: "purpose", DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "openehr"}, CodeString: "999"}},
		Target:  rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "SNOMED-CT"}, CodeString: "1"},
	}}
	calls = append(calls, valueCall("ordinal outside its list with no symbol code string, a finding inside it withdrawn while the walk holds its judgement", valueElement(mapped), mustCompileInline(t, elementValueOPT(ordinalChild)), validation.WithMissing([]string{"/value/symbol/mappings/0/purpose/defining_code"})))
	calls = append(calls, valueCall("ordinals, the first outside its list, the second with no symbol code string, which a depth limit leaves unreported past the cap", &rm.Cluster{
		ArchetypeNodeID:  "openEHR-EHR-CLUSTER.items.v1",
		Name:             rm.DVText{Value: "cluster"},
		ArchetypeDetails: archetypeDetails("openEHR-EHR-CLUSTER.items.v1"),
		Items: []rm.Item{
			&rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "a"}, Value: &rm.DVOrdinal{Value: 3, Symbol: codedAs("local", "at0009")}},
			&rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "b"}, Value: &rm.DVOrdinal{Value: 1, Symbol: codedAs("local", "")}},
		},
	}, mustCompileInline(t, clusterItemsOPT(ordinalChild))))
	summary := `<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>summary</rm_attribute_name>
<existence>` + fiInterval("1", "1") + `</existence>
<children xsi:type="C_COMPLEX_OBJECT"><rm_type_name>ITEM_TREE</rm_type_name>
<occurrences>` + fiInterval("1", "1") + `</occurrences><node_id>at0004</node_id></children>
</attributes>
<archetype_id>`
	summaryRequired := strings.Replace(historyOPT(fiInterval("0", "1"), fromLowerUnbounded("0")), "<archetype_id>", summary, 1)
	history := rmHistory(nil, nil)
	history.ArchetypeNodeID = "openEHR-EHR-HISTORY.other.v1"
	history.ArchetypeDetails = archetypeDetails("openEHR-EHR-HISTORY.other.v1")
	calls = append(calls, valueCall("history of another archetype with neither events nor the summary the template requires", history, mustCompileInline(t, summaryRequired)))
	return calls
}

// capsFor returns the caps to try on a call whose uncapped run reports n
// issues: every cap from 1 to n+1 when n is small, else 1, 2, a middle
// value, n-1, n and n+1.
func capsFor(n int) []int {
	if n <= 12 {
		caps := make([]int, n+1)
		for i := range caps {
			caps[i] = i + 1
		}
		return caps
	}
	return []int{1, 2, n / 2, n - 1, n, n + 1}
}

// issueKey writes every field of an issue, the value it carries as its
// text, so two runs that each build a new error value compare equal.
func issueKey(iss validation.Issue) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%d|%v", iss.Path, iss.Code, iss.Layer, iss.Rule, iss.Detail, iss.Severity, iss.Value.Reveal())
}

// keysOf returns the issueKey of each of issues.
func keysOf(issues []validation.Issue) []string {
	keys := make([]string, len(issues))
	for i, iss := range issues {
		keys[i] = issueKey(iss)
	}
	return keys
}

// capLimits are the limits each call runs under: the defaults, depth limits
// and visit limits that stop most documents early or late, one between them
// that stops a trial after the cap left issues out, and both.
var capLimits = []struct {
	name string
	lim  validation.Limits
}{
	{name: "default limits"},
	{name: "depth 2", lim: validation.Limits{Depth: 2}},
	{name: "depth 4", lim: validation.Limits{Depth: 4}},
	{name: "depth 5", lim: validation.Limits{Depth: 5}},
	{name: "nodes 7", lim: validation.Limits{Nodes: 7}},
	{name: "nodes 30", lim: validation.Limits{Nodes: 30}},
	{name: "nodes 60", lim: validation.Limits{Nodes: 60}},
	{name: "depth 7, nodes 150", lim: validation.Limits{Depth: 7, Nodes: 150}},
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — a capped call keeps exactly the first issues
// the call with no cap reports, in its order and with its values, counts the
// others in Omitted, and returns the same OK and Coverage, over corpus
// documents with and without their template, mutated copies decoded with
// their report of missing members, trials, refused content, list findings
// the template reports too, and each limit stopping the walk.
func TestValidator_REQ171_IssueCapKeepsTheFirstIssuesExactly(t *testing.T) {
	t.Parallel()
	calls := slices.Concat(corpusCapCalls(t), trialCapCalls(t), caseCapCalls(t))
	compared, omitted, stopped := 0, 0, 0
	for _, l := range capLimits {
		for _, call := range calls {
			want := call.run(validation.New(validation.WithLimits(l.lim)))
			if len(want.Coverage.Stopped) > 0 {
				stopped++
			}
			wantKeys := keysOf(want.Issues)
			for _, n := range capsFor(len(want.Issues)) {
				lim := l.lim
				lim.Issues = n
				got := call.run(validation.New(validation.WithLimits(lim)))
				kept := min(n, len(wantKeys))
				name := fmt.Sprintf("%s, %s, Issues %d", call.name, l.name, n)
				if gotKeys := keysOf(got.Issues); !slices.Equal(gotKeys, wantKeys[:kept]) {
					t.Errorf("%s: issues\n%s\nwant the first %d of the uncapped call's\n%s", name, strings.Join(gotKeys, "\n"), kept, strings.Join(wantKeys, "\n"))
				}
				if got.Omitted != len(wantKeys)-kept {
					t.Errorf("%s: Omitted = %d, want %d of the uncapped call's %d issues", name, got.Omitted, len(wantKeys)-kept, len(wantKeys))
				}
				if got.OK != want.OK || !reflect.DeepEqual(got.Coverage, want.Coverage) {
					t.Errorf("%s: OK %t, Coverage %+v; want the uncapped call's OK %t, Coverage %+v", name, got.OK, got.Coverage, want.OK, want.Coverage)
				}
				compared++
				omitted += got.Omitted
			}
		}
	}
	t.Logf("%d capped calls over %d documents, %d issues omitted, %d uncapped runs stopped by a limit", compared, len(calls), omitted, stopped)
	if compared < 1000 || omitted == 0 || stopped == 0 {
		t.Fatalf("%d capped calls, %d issues omitted, %d runs stopped: the comparison has gone blind", compared, omitted, stopped)
	}
}

// folder returns a FOLDER document as canonical JSON: a spine of FOLDERs
// depth levels deep holding leaves leaf FOLDERs, each named by an empty
// DV_TEXT, which the Reference Model rules report once per leaf.
func folder(depth, leaves int) []byte {
	var b strings.Builder
	for range depth {
		b.WriteString(`{"_type":"FOLDER","archetype_node_id":"at0","name":{"_type":"DV_TEXT","value":"s"},"folders":[`)
	}
	for i := range leaves {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"_type":"FOLDER","archetype_node_id":"a","name":{"_type":"DV_TEXT","value":""}}`)
	}
	for range depth {
		b.WriteString("]}")
	}
	return []byte(b.String())
}

// allocated returns the bytes the call to f allocates.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — past the cap the walk writes no path: on a
// document that breaks one rule in thousands of leaves deep in its tree, a
// call that keeps 100 issues allocates a small fraction of what a call that
// keeps them all allocates, though both find and count every issue. Not
// parallel: the allocation is counted for the whole process.
func TestValidator_REQ171_IssueCapBoundsWhatTheIssuesCost(t *testing.T) {
	const depth, leaves, kept = 120, 3000, 100
	var f rm.Folder
	if err := canjson.Unmarshal(folder(depth, leaves), &f); err != nil {
		t.Fatalf("decode the folder: %v", err)
	}
	all := validation.New(validation.WithLimits(validation.Limits{Nodes: 1_000_000}))
	capped := validation.New(validation.WithLimits(validation.Limits{Nodes: 1_000_000, Issues: kept}))
	var whole, first validation.Result
	whole = all.Validate(&f, nil) // warm the package's lazily built tables
	allBytes := allocated(func() { whole = all.Validate(&f, nil) })
	cappedBytes := allocated(func() { first = capped.Validate(&f, nil) })
	if len(whole.Issues) != leaves || whole.Omitted != 0 {
		t.Fatalf("the call with no cap reports %d issues and omits %d, want %d and 0", len(whole.Issues), whole.Omitted, leaves)
	}
	if len(first.Issues) != kept || first.Omitted != leaves-kept {
		t.Fatalf("the call capped at %d keeps %d issues and omits %d, want %d and %d", kept, len(first.Issues), first.Omitted, kept, leaves-kept)
	}
	t.Logf("a folder %d deep holding %d broken leaves: %d bytes with no cap, %d capped at %d (%.1f%%)", depth, leaves, allBytes, cappedBytes, kept, 100*float64(cappedBytes)/float64(allBytes))
	if cappedBytes*5 > allBytes {
		t.Errorf("the call capped at %d issues allocates %d bytes, more than a fifth of the %d the call with no cap allocates", kept, cappedBytes, allBytes)
	}
}

// Covers REQ-171
//
// REQ-171 § Surface — Issues zero or negative keeps every issue, and so do
// the package-level entry points and a Validator built with no options, each
// with Omitted 0; a guard omits nothing either.
func TestValidator_REQ171_IssueCapIsOffByDefault(t *testing.T) {
	t.Parallel()
	comp := reusedComposition("", "", "")
	c := mustCompileSyntheticOPT(t, reusedArchetypeOPTWith(reusedObservationWithData(t, "", 0, "at0099")))
	want := validation.New().Validate(comp, c)
	if len(want.Issues) < 2 {
		t.Fatalf("Validate reports %d issues, too few to show a cap", len(want.Issues))
	}
	for _, tc := range []struct {
		name string
		r    validation.Result
	}{
		{name: "Issues 0", r: validation.New(validation.WithLimits(validation.Limits{Issues: 0})).Validate(comp, c)},
		{name: "Issues -1", r: validation.New(validation.WithLimits(validation.Limits{Issues: -1})).Validate(comp, c)},
		{name: "the zero Validator", r: new(validation.Validator).Validate(comp, c)},
		{name: "package-level Validate", r: validation.Validate(comp, c)},
		{name: "package-level ValidateComposition", r: validation.ValidateComposition(comp, c)},
	} {
		if got := keysOf(tc.r.Issues); !slices.Equal(got, keysOf(want.Issues)) || tc.r.Omitted != 0 {
			t.Errorf("%s: %d issues, Omitted %d; want all %d, Omitted 0", tc.name, len(got), tc.r.Omitted, len(want.Issues))
		}
	}
	rmOnly := validation.ValidateRM(comp)
	if len(rmOnly.Issues) == 0 || rmOnly.Omitted != 0 {
		t.Errorf("ValidateRM: %d issues, Omitted %d; want some, Omitted 0", len(rmOnly.Issues), rmOnly.Omitted)
	}
	capped := validation.New(validation.WithLimits(validation.Limits{Issues: 1}))
	if r := capped.Validate(nil, c); r.Omitted != 0 || len(r.Issues) != 1 {
		t.Errorf("capped Validate(nil): %d issues, Omitted %d; want the one guard issue, Omitted 0", len(r.Issues), r.Omitted)
	}
}

// spineOPT returns an OPT rooted at a CLUSTER whose items allow one CLUSTER
// at0002, whose items allow another, depth levels down; the items of the
// last allow any number of ELEMENTs at0001 whose value is leaf.
func spineOPT(depth int, leaf string) string {
	const unbounded = `<occurrences><lower_included>true</lower_included><upper_included>false</upper_included>` +
		`<lower_unbounded>false</lower_unbounded><upper_unbounded>true</upper_unbounded><lower>0</lower></occurrences>`
	var b strings.Builder
	for range depth {
		b.WriteString(`<attributes xsi:type="C_MULTIPLE_ATTRIBUTE"><rm_attribute_name>items</rm_attribute_name>
<children xsi:type="C_COMPLEX_OBJECT"><rm_type_name>CLUSTER</rm_type_name>` + unbounded + `<node_id>at0002</node_id>`)
	}
	b.WriteString(`<attributes xsi:type="C_MULTIPLE_ATTRIBUTE"><rm_attribute_name>items</rm_attribute_name>
<children xsi:type="C_COMPLEX_OBJECT"><rm_type_name>ELEMENT</rm_type_name>` + unbounded + `<node_id>at0001</node_id>
<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>value</rm_attribute_name>` + leaf + `</attributes>
</children></attributes>`)
	for range depth {
		b.WriteString(`</children></attributes>`)
	}
	return `<?xml version="1.0"?>
<template xmlns="http://schemas.openehr.org/v1" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
<template_id><value>cluster-spine</value></template_id><concept>cluster-spine</concept>
<language><terminology_id><value>ISO_639-1</value></terminology_id><code_string>en</code_string></language>
<definition><rm_type_name>CLUSTER</rm_type_name><node_id>at0000</node_id>` + b.String() + `
<archetype_id><value>openEHR-EHR-CLUSTER.spine.v1</value></archetype_id></definition>
</template>`
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — past the cap the walk writes no path, under
// a template too: on a CLUSTER whose own rules report its missing
// archetype_details, a finding the end of its visit may withdraw by its
// path, and whose spine of CLUSTERs ends, deep down, in a CLUSTER of
// ELEMENTs whose coded values each break a rule of their own and then a
// CLUSTER of ELEMENTs the template refuses, a call that keeps 10 issues
// allocates a small fraction of what a call that keeps them all allocates.
// Each coded value's finding counts toward the cap once that value's visit
// ends, and the walk records no refusal that no finding can be withdrawn by.
// Not parallel: the allocation is counted for the whole process.
func TestValidator_REQ171_IssueCapBoundsWhatTemplatedIssuesCost(t *testing.T) {
	const depth, pairs, kept = 80, 1500, 10
	spine := func(items []rm.Item) rm.Item {
		return &rm.Cluster{ArchetypeNodeID: "at0002", Name: rm.DVText{Value: "spine"}, Items: items}
	}
	coded := make([]rm.Item, pairs)
	refused := make([]rm.Item, pairs)
	for i := range pairs {
		coded[i] = &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "coded"}, Value: &rm.DVCodedText{
			Value:        "x",
			Mappings:     []rm.TermMapping{}, // present and empty: DV_TEXT.Mappings_valid
			DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "local"}, CodeString: "at0001"},
		}}
		refused[i] = &rm.Element{ArchetypeNodeID: "at9999", Name: rm.DVText{Value: "refused"}, Value: &rm.DVText{Value: "x"}}
	}
	// The coded items' findings come first: the walk reports the refusals of
	// a list before it visits the list's items.
	items := []rm.Item{spine(coded), spine(refused)}
	for range depth - 1 {
		items = []rm.Item{spine(items)}
	}
	// No archetype_details: LOCATABLE.Archetyped_valid, at the root.
	root := &rm.Cluster{ArchetypeNodeID: "openEHR-EHR-CLUSTER.spine.v1", Name: rm.DVText{Value: "cluster"}, Items: items}
	c := mustCompileInline(t, spineOPT(depth, dvCodedTextChild))
	all := validation.New(validation.WithLimits(validation.Limits{Nodes: 1_000_000}))
	capped := validation.New(validation.WithLimits(validation.Limits{Nodes: 1_000_000, Issues: kept}))
	var whole, first validation.Result
	whole = all.Validate(root, c) // warm the package's lazily built tables
	allBytes := allocated(func() { whole = all.Validate(root, c) })
	cappedBytes := allocated(func() { first = capped.Validate(root, c) })
	if len(whole.Issues) != 2*pairs+1 || whole.Omitted != 0 {
		t.Fatalf("the call with no cap reports %d issues and omits %d, want %d and 0", len(whole.Issues), whole.Omitted, 2*pairs+1)
	}
	if len(first.Issues) != kept || first.Omitted != len(whole.Issues)-kept {
		t.Fatalf("the call capped at %d keeps %d issues and omits %d, want %d and %d", kept, len(first.Issues), first.Omitted, kept, len(whole.Issues)-kept)
	}
	t.Logf("a cluster %d deep holding %d refused and %d coded items: %d bytes with no cap, %d capped at %d (%.1f%%)", depth, pairs, pairs, allBytes, cappedBytes, kept, 100*float64(cappedBytes)/float64(allBytes))
	if cappedBytes*5 > allBytes {
		t.Errorf("the call capped at %d issues allocates %d bytes, more than a fifth of the %d the call with no cap allocates", kept, cappedBytes, allBytes)
	}
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — past the cap the walk writes no path for
// the issues of a primitive constraint whose judgement it holds until the RM
// rules have reported the parts of the value it reads as absent: on a spine
// of CLUSTERs ending, deep down, in thousands of ELEMENTs whose values leave
// a part the constraint reads blank, a call that keeps 10 issues allocates a
// small fraction of what a call that keeps them all allocates. A coded value
// with no code string, in a terminology the C_CODE_PHRASE does not name,
// draws the RM's `required` at its code string and the constraint's finding
// of its terminology; a quantity with no units draws the RM's `required` at
// its units, and the constraint draws on the whole value only if that were
// not reported. Not parallel: the allocation is counted for the whole
// process.
func TestValidator_REQ171_IssueCapBoundsWhatHeldJudgementsCost(t *testing.T) {
	const depth, leaves, kept = 80, 3000, 10
	for _, tc := range []struct {
		name  string
		leaf  string
		value func() rm.DataValue
		// perLeaf is the issues the call with no cap reports for each leaf.
		perLeaf int
	}{
		{
			name: "coded values with no code string, in another terminology",
			leaf: dvCodedTextChild,
			value: func() rm.DataValue {
				return &rm.DVCodedText{Value: "x", DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "SNOMED-CT"}}}
			},
			perLeaf: 2,
		},
		{
			name:    "quantities with no units",
			leaf:    quantityIn("kg"),
			value:   func() rm.DataValue { return &rm.DVQuantity{Magnitude: 80} },
			perLeaf: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spine := func(items []rm.Item) rm.Item {
				return &rm.Cluster{ArchetypeNodeID: "at0002", Name: rm.DVText{Value: "spine"}, Items: items}
			}
			elements := make([]rm.Item, leaves)
			for i := range elements {
				elements[i] = &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "leaf"}, Value: tc.value()}
			}
			items := []rm.Item{spine(elements)}
			for range depth - 1 {
				items = []rm.Item{spine(items)}
			}
			root := &rm.Cluster{
				ArchetypeNodeID:  "openEHR-EHR-CLUSTER.spine.v1",
				Name:             rm.DVText{Value: "cluster"},
				ArchetypeDetails: archetypeDetails("openEHR-EHR-CLUSTER.spine.v1"),
				Items:            items,
			}
			c := mustCompileInline(t, spineOPT(depth, tc.leaf))
			all := validation.New(validation.WithLimits(validation.Limits{Nodes: 1_000_000}))
			capped := validation.New(validation.WithLimits(validation.Limits{Nodes: 1_000_000, Issues: kept}))
			var whole, first validation.Result
			whole = all.Validate(root, c) // warm the package's lazily built tables
			allBytes := allocated(func() { whole = all.Validate(root, c) })
			cappedBytes := allocated(func() { first = capped.Validate(root, c) })
			if len(whole.Issues) != tc.perLeaf*leaves || whole.Omitted != 0 {
				t.Fatalf("the call with no cap reports %d issues and omits %d, want %d and 0", len(whole.Issues), whole.Omitted, tc.perLeaf*leaves)
			}
			if !slices.Equal(keysOf(first.Issues), keysOf(whole.Issues[:kept])) || first.Omitted != len(whole.Issues)-kept {
				t.Fatalf("the call capped at %d keeps %d issues and omits %d, want the first %d of the call with no cap and %d", kept, len(first.Issues), first.Omitted, kept, len(whole.Issues)-kept)
			}
			t.Logf("a cluster %d deep holding %d leaves: %d bytes with no cap, %d capped at %d (%.1f%%)", depth, leaves, allBytes, cappedBytes, kept, 100*float64(cappedBytes)/float64(allBytes))
			if cappedBytes*5 > allBytes {
				t.Errorf("the call capped at %d issues allocates %d bytes, more than a fifth of the %d the call with no cap allocates", kept, cappedBytes, allBytes)
			}
		})
	}
}
