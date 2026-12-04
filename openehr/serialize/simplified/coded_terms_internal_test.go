package simplified

import (
	"errors"
	"testing"
)

// TestCodedTermsOpenAlternative pins REQ-053's "A value the template
// refuses": where two DV_CODED_TEXT alternatives at one path name one
// terminology and one of them lists no code, the path admits any code of
// that terminology, so a code with no |value there is a missing suffix, not a
// value the template refuses, in either order the alternatives are met.
func TestCodedTermsOpenAlternative(t *testing.T) {
	const path = "/data[at0001]/items[at0005]/value"
	closed := func() codedTerms {
		return codedTerms{terminology: "SNOMED-CT", listed: map[string]bool{"1": true}, texts: map[string]string{"1": "one"}}
	}
	open := func() codedTerms {
		return codedTerms{terminology: "SNOMED-CT", listed: map[string]bool{}, texts: map[string]string{}}
	}
	body := func(code string) map[string]any {
		return map[string]any{"_type": "DV_CODED_TEXT", "defining_code": map[string]any{
			"code_string":    code,
			"terminology_id": map[string]any{"_type": "TERMINOLOGY_ID", "value": "SNOMED-CT"},
		}}
	}
	for _, tc := range []struct {
		name  string
		terms []codedTerms
		code  string
		// template is whether the refusal is a value the template refuses;
		// text, where set, is the value decode completes instead.
		template bool
		text     string
	}{
		{name: "closed alone, unlisted code", terms: []codedTerms{closed()}, code: "2", template: true},
		{name: "two closed, unlisted code", terms: []codedTerms{closed(), {terminology: "SNOMED-CT", listed: map[string]bool{"3": true}, texts: map[string]string{}}}, code: "2", template: true},
		{name: "closed then open, unlisted code", terms: []codedTerms{closed(), open()}, code: "2"},
		{name: "open then closed, unlisted code", terms: []codedTerms{open(), closed()}, code: "2"},
		{name: "closed then open, listed code", terms: []codedTerms{closed(), open()}, code: "1", text: "one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := &templateIndex{codedValues: map[string]codedTerms{}}
			for _, terms := range tc.terms {
				x.addCodedTerms(path, terms)
			}
			dv := body(tc.code)
			err := x.completeCodedText(dv, path)
			if tc.text != "" {
				if err != nil || dv["value"] != tc.text {
					t.Fatalf("completeCodedText = %v, value %v; want nil, %q", err, dv["value"], tc.text)
				}
				return
			}
			if !errors.Is(err, ErrUnsupportedDatatype) {
				t.Fatalf("completeCodedText = %v; want ErrUnsupportedDatatype", err)
			}
			if got := errors.Is(err, ErrTemplateConstraint); got != tc.template {
				t.Fatalf("errors.Is(%v, ErrTemplateConstraint) = %v; want %v", err, got, tc.template)
			}
		})
	}
}

// TestOrdinalOpenAlternative pins the same rule for a DV_ORDINAL: where a
// DV_ORDINAL alternative at the path has no C_DV_ORDINAL, an unlisted code
// with no |value is a missing suffix, under the compiled path and under its
// bare alias alike.
func TestOrdinalOpenAlternative(t *testing.T) {
	const (
		path = "/data[at0001]/items[at0005,'Score']/value"
		bare = "/data[at0001]/items[at0005]/value"
	)
	body := func() map[string]any {
		return map[string]any{"_type": "DV_ORDINAL", "value": 1, "symbol": map[string]any{
			"defining_code": map[string]any{"code_string": "at0099"},
		}}
	}
	if got := bareAQLPath(path); got != bare {
		t.Fatalf("bareAQLPath(%q) = %q; want %q", path, got, bare)
	}
	for _, tc := range []struct {
		name     string
		pairsAt  string
		openAt   []string
		template bool
	}{
		{name: "pairs alone", pairsAt: path, template: true},
		{name: "pairs and an open alternative", pairsAt: path, openAt: []string{path, bare}},
		{name: "pairs and an open alternative, bare alias", pairsAt: bare, openAt: []string{bare}},
		{name: "an open alternative under another name only", pairsAt: path, openAt: []string{bare}, template: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := &templateIndex{
				ordinalCodes: map[string]map[string]ordinalCode{tc.pairsAt: {"at0015": {value: 1, text: "one"}}},
				anyOrdinal:   map[string]bool{},
			}
			for _, p := range tc.openAt {
				x.anyOrdinal[p] = true
			}
			err := x.completeOrdinal(body(), path)
			if !errors.Is(err, ErrUnsupportedDatatype) {
				t.Fatalf("completeOrdinal = %v; want ErrUnsupportedDatatype", err)
			}
			if got := errors.Is(err, ErrTemplateConstraint); got != tc.template {
				t.Fatalf("errors.Is(%v, ErrTemplateConstraint) = %v; want %v", err, got, tc.template)
			}
		})
	}
}
