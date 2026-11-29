package validation

// limits_issues_internal_test.go: REQ-171 § Cycles and limits — a rule's
// finding past the cap on the issues a call keeps is held as a stub, the
// node's path apart, and the end of the node's visit withdraws it as it
// would withdraw the finding, without writing its path; the walk records a
// refused or absent path under the cap only while a finding may be withdrawn
// by it, and leaves no issue pending once it ends.

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// Covers REQ-171
//
// REQ-171 § One walk, § Cycles and limits — a stub of a rule's finding lies
// at or below the path of refused or absent content exactly where the
// finding would: stubAtOrBelow, which reads the node's path by its length
// alone, agrees with isAtOrBelow on the finding's written path, at the root,
// where a sub-path stands alone and the node's own path is "/", and below
// it, for the paths of content at, inside, beside and below the node. A
// path's length is the length of the path String writes.
func TestStubAtOrBelow_REQ171_AgreesWithTheWrittenPath(t *testing.T) {
	t.Parallel()
	var stack pathStack
	root := issuePath{}
	content := stack.attribute(root, "content")
	item := stack.item(content, predicate{id: "openEHR-EHR-OBSERVATION.x.v1", kind: predicateID})
	data := stack.attribute(item, "data")
	subs := []string{"", "/archetype_details", "/archetype_details/archetype_id/value", "/name", "/links"}
	suffixes := []string{"", "/archetype_details", "/archetype_details/archetype_id", "/archetype_details_x", "/name", "/name/value", "/names", "[2]", "/links[1]"}
	compared := 0
	for _, at := range []issuePath{root, content, item, data} {
		if got, want := at.size(), len(at.String()); got != want {
			t.Errorf("size of %q = %d, want %d, the length String writes", at.String(), got, want)
		}
		var unders []string
		for _, suffix := range suffixes {
			if suffix == "" {
				unders = append(unders, at.String())
				continue
			}
			unders = append(unders, at.join(suffix))
		}
		for _, sub := range subs {
			written := at.String()
			if sub != "" {
				written = at.join(sub)
			}
			for _, under := range unders {
				if got, want := stubAtOrBelow(at, at.size(), sub, under), isAtOrBelow(written, under); got != want {
					t.Errorf("stubAtOrBelow(%q, %q, %q) = %t, want %t, as isAtOrBelow(%q, %q)", at.String(), sub, under, got, want, written, under)
				}
				compared++
			}
		}
	}
	if compared == 0 {
		t.Fatal("compared no path")
	}
}

// capClusterOPT is a CLUSTER whose items allow any number of ELEMENTs at0001,
// which the template prohibits a null_flavour and whose value is a
// DV_QUANTITY in kg from 0 to 1000.
const capClusterOPT = `<?xml version="1.0"?>
<template xmlns="http://schemas.openehr.org/v1" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
<template_id><value>cap-cluster</value></template_id><concept>cap-cluster</concept>
<language><terminology_id><value>ISO_639-1</value></terminology_id><code_string>en</code_string></language>
<definition><rm_type_name>CLUSTER</rm_type_name><node_id>at0000</node_id>
<attributes xsi:type="C_MULTIPLE_ATTRIBUTE"><rm_attribute_name>items</rm_attribute_name>
<children xsi:type="C_COMPLEX_OBJECT"><rm_type_name>ELEMENT</rm_type_name>
<occurrences><lower_included>true</lower_included><upper_included>false</upper_included><lower_unbounded>false</lower_unbounded><upper_unbounded>true</upper_unbounded><lower>0</lower></occurrences>
<node_id>at0001</node_id>
<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>null_flavour</rm_attribute_name>
<existence><lower_included>true</lower_included><upper_included>true</upper_included><lower_unbounded>false</lower_unbounded><upper_unbounded>false</upper_unbounded><lower>0</lower><upper>0</upper></existence>
</attributes>
<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>value</rm_attribute_name>
<children xsi:type="C_DV_QUANTITY"><rm_type_name>DV_QUANTITY</rm_type_name><node_id></node_id>
<list><magnitude><lower_included>true</lower_included><upper_included>true</upper_included><lower_unbounded>false</lower_unbounded><upper_unbounded>false</upper_unbounded><lower>0.0</lower><upper>1000.0</upper></magnitude><units>kg</units></list>
</children>
</attributes></children></attributes>
<archetype_id><value>openEHR-EHR-CLUSTER.cap_cluster.v1</value></archetype_id></definition>
</template>`

// capCluster returns the compiled capClusterOPT and a CLUSTER of it with
// items, with no archetype_details when archetyped is false.
func capCluster(t *testing.T, archetyped bool, items ...rm.Item) (*templatecompile.Compiled, *rm.Cluster) {
	t.Helper()
	opt, err := aom14.ReadOperationalTemplate(strings.NewReader(capClusterOPT))
	if err != nil {
		t.Fatalf("ReadOperationalTemplate: %v", err)
	}
	c, err := templatecompile.Compile(opt)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	const id = "openEHR-EHR-CLUSTER.cap_cluster.v1"
	root := &rm.Cluster{ArchetypeNodeID: id, Name: rm.DVText{Value: "cluster"}, Items: items}
	if archetyped {
		root.ArchetypeDetails = &rm.Archetyped{ArchetypeID: rm.ArchetypeID{Value: id}, RMVersion: "1.1.0"}
	}
	return c, root
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — the issues the cap counts as pending, those
// a later step may still withdraw or replace, are each settled by the step
// that may: once the walk ends under any cap, none is pending. The CLUSTER's
// own rules report its missing archetype_details, the rules of each quantity
// its precision, and the walk holds its judgement of the quantity whose
// magnitude is absent until it has visited the quantity's attributes.
func TestEngine_REQ171_IssueCapLeavesNothingPending(t *testing.T) {
	t.Parallel()
	var items []rm.Item
	for range 3 {
		items = append(items, &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "weight"}, Value: &rm.DVQuantity{Magnitude: 80, Units: "g", Precision: new(rm.Integer(-7))}})
	}
	c, root := capCluster(t, false, items...)
	all, _ := engineWalk(root, c, Limits{}, WithMissing([]string{"/items/0/value/magnitude"}))
	if len(all.Issues) < 6 {
		t.Fatalf("engineWalk(CLUSTER of quantities) reports %d issues, too few to cap", len(all.Issues))
	}
	for n := 1; n <= len(all.Issues)+1; n++ {
		_, e := engineWalk(root, c, Limits{Issues: n}, WithMissing([]string{"/items/0/value/magnitude"}))
		if e == nil {
			t.Fatalf("engineWalk(CLUSTER of quantities, Issues %d) returned no engine: a guard refused the call", n)
		}
		if e.found.pending != 0 {
			t.Errorf("engineWalk(CLUSTER of quantities, Issues %d) ends with %d issues pending, want 0", n, e.found.pending)
		}
	}
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — under a cap, the walk keeps the path of
// refused content, or of a member read as absent, only while a finding the
// end of an open visit may withdraw lies at or below it. Each ELEMENT's
// rules find its null flavour coded outside its group, a finding the refusal
// of the prohibited null_flavour withdraws: the walk records each refusal
// for its ELEMENT's visit and drops it once that visit ends, so none is left
// when the walk ends, while a call with no cap records every one. So it does
// with the absence of an rm_version whose blank value the rules of the
// archetype_details report.
func TestEngine_REQ171_IssueCapDropsRecordsNothingReads(t *testing.T) {
	t.Parallel()
	var items []rm.Item
	for range 3 {
		// 999 is no null flavour of the openEHR terminology.
		flavour := &rm.DVCodedText{Value: "unknown", DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "openehr"}, CodeString: "999"}}
		items = append(items, &rm.Element{ArchetypeNodeID: "at0001", Name: rm.DVText{Value: "flavoured"}, NullFlavour: flavour})
	}
	c, root := capCluster(t, true, items...)
	all, e := engineWalk(root, c, Limits{})
	if e == nil {
		t.Fatal("engineWalk(CLUSTER of null flavours) returned no engine: a guard refused the call")
	}
	want := []string{"/items[1]/null_flavour", "/items[2]/null_flavour", "/items[3]/null_flavour"}
	if !slices.Equal(e.refused, want) {
		t.Fatalf("engineWalk(CLUSTER of null flavours) with no cap refused %q, want %q", e.refused, want)
	}
	for n := 1; n <= len(all.Issues); n++ {
		_, e := engineWalk(root, c, Limits{Issues: n})
		if len(e.refused) != 0 {
			t.Errorf("engineWalk(CLUSTER of null flavours, Issues %d) ends with refusals %q recorded, want none: no finding is left to withdraw", n, e.refused)
		}
	}

	// The archetype_details' rules find its rm_version blank, a finding the
	// absence of rm_version a decode's report names withdraws.
	c, root = capCluster(t, true, items...)
	root.ArchetypeDetails.RMVersion = ""
	missing := WithMissing([]string{"/archetype_details/rm_version"})
	all, e = engineWalk(root, c, Limits{}, missing)
	if want := []string{"/archetype_details/rm_version"}; !slices.Equal(e.absent, want) {
		t.Fatalf("engineWalk(CLUSTER, WithMissing(/archetype_details/rm_version)) with no cap read %q as absent, want %q", e.absent, want)
	}
	for n := 1; n <= len(all.Issues); n++ {
		_, e := engineWalk(root, c, Limits{Issues: n}, missing)
		if len(e.absent) != 0 {
			t.Errorf("engineWalk(CLUSTER, WithMissing(/archetype_details/rm_version), Issues %d) ends with %q recorded as absent, want none: no finding is left to withdraw", n, e.absent)
		}
	}
}

// Covers REQ-171
//
// REQ-171 § Cycles and limits — whether a finding of an open visit may lie
// at or below a path, read from the path's steps without writing it, agrees
// with isAtOrBelow on the written paths wherever the finding's path adds
// attributes alone to its node's, as a rule's does, at the root and below
// it, and errs only towards keeping the path where the finding's path goes
// on with a predicate.
func TestTailAtOrBelow_REQ171_IssueCapReadsWhatTheWrittenPathReads(t *testing.T) {
	t.Parallel()
	var stack pathStack
	root := issuePath{}
	content := stack.attribute(root, "content")
	item := stack.item(content, predicate{id: "openEHR-EHR-OBSERVATION.x.v1", kind: predicateID})
	data := stack.attribute(item, "data")
	events := stack.attribute(data, "events")
	event := stack.item(events, predicate{kind: predicatePosition, pos: 2})
	bare := stack.item(stack.attribute(event, "items"), predicate{kind: predicateNone})
	name := stack.attribute(bare, "name")
	// No content is refused at the root, so the root is no path a finding is
	// read against, only one a finding's node may be at.
	paths := []issuePath{root, content, item, data, events, event, bare, name}
	tails := []string{"", "/", "/content", "/contents", "/content[openEHR-EHR-OBSERVATION.x.v1]", "/content[1]", "/data", "/data/events", "/data/events[2]", "/data/eventsx", "/events", "/events[2]/items", "/items/name", "/name", "/name/value", "/names", "/archetype_details"}
	compared := 0
	for i, at := range paths {
		for _, p := range paths[max(i, 1):] {
			for _, tail := range tails {
				var written string
				if at.n > 0 {
					written = at.String() + tail
				} else {
					// At the root a finding's path stands alone, "/" for the root's.
					tail = cmp.Or(tail, "/")
					written = tail
				}
				got, want := tailAtOrBelow(p, at.n, tail), isAtOrBelow(written, p.String())
				if want && !got {
					t.Errorf("tailAtOrBelow(%q, from %q, %q) = false, want true, as isAtOrBelow(%q, %q)", p.String(), at.String(), tail, written, p.String())
				}
				if got != want && !strings.Contains(strings.TrimPrefix(written, p.String()), "[") && !strings.Contains(tail, "[") {
					t.Errorf("tailAtOrBelow(%q, from %q, %q) = %t, want %t, as isAtOrBelow(%q, %q)", p.String(), at.String(), tail, got, want, written, p.String())
				}
				compared++
			}
		}
	}
	if compared == 0 {
		t.Fatal("compared no path")
	}
}
