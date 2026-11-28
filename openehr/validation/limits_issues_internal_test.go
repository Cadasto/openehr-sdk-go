package validation

// limits_issues_internal_test.go: REQ-171 § Cycles and limits — a rule's
// finding past the cap on the issues a call keeps is held as a stub, the
// node's path apart, and the end of the node's visit withdraws it as it
// would withdraw the finding, without writing its path.

import "testing"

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
