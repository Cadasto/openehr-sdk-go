package instance_test

// semantic_fill_test.go: under RandomFill, the open values of an ELEMENT
// that its name gives a meaning to are plausible values of that meaning,
// read in the context of the party or archetype root around the ELEMENT, and
// under ExampleFill they stay as they were (REQ-107 Leaf values, Clock).

import (
	"bytes"
	"fmt"
	mrand "math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/instance"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// semanticSeeds is how many seeds each RandomFill check below draws with.
const semanticSeeds = 20

// fallbackShape reports whether got is the value RandomFill gives the open
// text of an ELEMENT named name that gives no kind of value: the name, a
// space and a number from 1 to 9999, written with no leading zero.
func fallbackShape(name, got string) bool {
	digits, ok := strings.CutPrefix(got, name+" ")
	if !ok || digits == "" || digits[0] == '0' {
		return false
	}
	n, err := strconv.Atoi(digits)
	return err == nil && n >= 1 && n <= 9999 && strconv.Itoa(n) == digits
}

// namedTerm is the term definition that names at0001 text.
func namedTerm(text string) string {
	return `<term_definitions code="at0001"><items id="text">` + text + `</items></term_definitions>`
}

// optNamedValue is a CLUSTER template holding the ELEMENT at0001, named
// name, whose value is value.
func optNamedValue(name, value string) string {
	return optTemplate("CLUSTER", namedTerm(name), optMultiple("items", optNode("ELEMENT", "at0001", optSingle("value", value))))
}

// randomOptions is a RandomFill setting under policy drawing from seed.
func randomOptions(policy instance.Policy, seed uint64) instance.Options {
	return instance.Options{
		Policy:      policy,
		ValueFill:   instance.RandomFill,
		ValueSource: mrand.NewPCG(seed, 2),
		Now:         defaultsNow,
	}
}

// TestREQ107_UnknownNameTakesTheFallbackShape: under RandomFill the open
// text of an ELEMENT whose name gives no kind of value is the name, a
// space and a number from 1 to 9999; under ExampleFill it is the name.
//
// Covers REQ-107
func TestREQ107_UnknownNameTakesTheFallbackShape(t *testing.T) {
	t.Parallel()
	const name = "Zorblat"
	c := compileOPTText(t, optNamedValue(name, optNode("DV_TEXT", "")), true)
	for seed := range uint64(semanticSeeds) {
		out, err := instance.Generate(t.Context(), c, randomOptions(instance.Medium, seed))
		if err != nil {
			t.Fatalf("Generate with seed %d: %v", seed, err)
		}
		if got := commentValue[*rm.DVText](t, out).Value; !fallbackShape(name, got) {
			t.Errorf("seed %d: DV_TEXT.value = %q, want %q, a space and a number from 1 to 9999", seed, got, name)
		}
		checkValid(t, out, c)
	}
	out, err := instance.Generate(t.Context(), c, instance.Options{Now: defaultsNow})
	if err != nil {
		t.Fatalf("Generate under ExampleFill: %v", err)
	}
	if got := commentValue[*rm.DVText](t, out).Value; got != name {
		t.Errorf("ExampleFill: DV_TEXT.value = %q, want the name %q", got, name)
	}
}

// TestREQ107_ListedStringWinsOverTheName: a C_STRING that lists the
// strings of an ELEMENT's DV_TEXT value wins over the value the name gives,
// under both value fills.
//
// Covers REQ-107
func TestREQ107_ListedStringWinsOverTheName(t *testing.T) {
	t.Parallel()
	listed := optNode("DV_TEXT", "", optSingle("value", optPrimitive("STRING", "C_STRING", "<list>Alpha</list><list>Beta</list>")))
	eachSetting(t, optNamedValue("Given name", listed), func(t *testing.T, _ instance.Options, out any) {
		if got := commentValue[*rm.DVText](t, out).Value; got != "Alpha" && got != "Beta" {
			t.Errorf("DV_TEXT.value = %q, want a member of the list, Alpha or Beta", got)
		}
	})
}

// referenceTemplate compiles the vendored reference template id.
func referenceTemplate(t *testing.T, id string) *templatecompile.Compiled {
	t.Helper()
	opt, err := readOPTFile(filepath.Join(fixtures.ReferenceTemplatesDir(), id+".opt"))
	if err != nil {
		t.Fatalf("read %s: %v", id, err)
	}
	c, err := templatecompile.Compile(opt)
	if err != nil {
		t.Fatalf("Compile %s: %v", id, err)
	}
	return c
}

// elementTexts returns the text of every plain DV_TEXT value of an ELEMENT
// named name that an archetype root holds directly, in the archetype's own
// structure and not in an archetype it holds: the root out where archetype
// is "", and otherwise every root in out whose archetype_node_id is
// archetype.
func elementTexts(t *testing.T, out any, archetype, name string) []string {
	t.Helper()
	data, err := canjson.Marshal(out)
	if err != nil {
		t.Fatalf("canjson.Marshal: %v", err)
	}
	var texts []string
	var walk func(v any, top bool)
	walk = func(v any, top bool) {
		switch x := v.(type) {
		case map[string]any:
			if !top {
				if _, held := x["archetype_details"]; held {
					return
				}
			}
			if x["_type"] == "ELEMENT" {
				n, _ := x["name"].(map[string]any)
				value, _ := x["value"].(map[string]any)
				if n["value"] == name && value["_type"] == "DV_TEXT" {
					s, _ := value["value"].(string)
					texts = append(texts, s)
				}
			}
			for _, member := range x {
				walk(member, false)
			}
		case []any:
			for _, member := range x {
				walk(member, false)
			}
		}
	}
	doc := decodeJSON(t, data)
	if archetype == "" {
		walk(doc, true)
		return texts
	}
	var find func(v any)
	find = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if x["archetype_node_id"] == archetype {
				walk(x, true)
			}
			for _, member := range x {
				find(member)
			}
		case []any:
			for _, member := range x {
				find(member)
			}
		}
	}
	find(doc)
	return texts
}

// TestREQ107_DemographicNamesTakePlausibleValues: under RandomFill the
// Full name of a PERSON is a person's name, neither the ELEMENT's name nor
// the fallback, the bare Name of a GROUP is a group's name, read in the
// context of the GROUP root, as the ORGANISATION's own is an organisation's
// name, and the bare Name of the CLUSTER.person a PERSON or an ORGANISATION
// holds is a person's name, read in the context the CLUSTER's concept,
// person, names, and not an organisation's name, each differing across
// seeds. Under ExampleFill each keeps its ELEMENT's name. The output
// validates.
//
// Covers REQ-107
func TestREQ107_DemographicNamesTakePlausibleValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		// archetype is the archetype root that holds the ELEMENT, or ""
		// for the template's root; root is the party class whose context
		// the ELEMENT's name is read in.
		template, archetype, root, element string
	}{
		{template: "openEHR-DEMOGRAPHIC-PERSON.t_patient.v1.0.0", root: "PERSON", element: "Full name"},
		{template: "openEHR-DEMOGRAPHIC-GROUP.t_group.v1.0.0", root: "GROUP", element: "Name"},
		{template: "openEHR-DEMOGRAPHIC-PERSON.t_patient.v1.0.0", archetype: "openEHR-EHR-CLUSTER.person.v1", root: "PERSON", element: "Name"},
		{template: "openEHR-DEMOGRAPHIC-ORGANISATION.t_organisation.v1.0.0", root: "ORGANISATION", element: "Name"},
		{template: "openEHR-DEMOGRAPHIC-ORGANISATION.t_organisation.v1.0.0", archetype: "openEHR-EHR-CLUSTER.person.v1", root: "PERSON", element: "Name"},
	}
	for _, tc := range cases {
		t.Run(tc.template+"/"+tc.archetype+"/"+tc.element, func(t *testing.T) {
			t.Parallel()
			c := referenceTemplate(t, tc.template)
			seen := map[string]bool{}
			for seed := range uint64(semanticSeeds) {
				out, err := instance.Generate(t.Context(), c, randomOptions(instance.Medium, seed))
				if err != nil {
					t.Fatalf("Generate with seed %d: %v", seed, err)
				}
				texts := elementTexts(t, out, tc.archetype, tc.element)
				if len(texts) == 0 {
					t.Fatalf("seed %d: no %s ELEMENT with a DV_TEXT value in the %s root %s", seed, tc.element, tc.root, tc.archetype)
				}
				for _, got := range texts {
					seen[got] = true
					switch {
					case got == tc.element || fallbackShape(tc.element, got):
						t.Errorf("seed %d: %s = %q, want a value the name gives, not the name or its fallback", seed, tc.element, got)
					case !instance.PlausibleText(tc.element, tc.root, got):
						t.Errorf("seed %d: %s = %q, want a drawn value of the kind %s gives in a %s", seed, tc.element, got, tc.element, tc.root)
					}
				}
				checkValid(t, out, c)
			}
			if len(seen) < 2 {
				t.Errorf("%s took %d value over %d seeds, want values that differ", tc.element, len(seen), semanticSeeds)
			}
			out, err := instance.Generate(t.Context(), c, instance.Options{Now: defaultsNow})
			if err != nil {
				t.Fatalf("Generate under ExampleFill: %v", err)
			}
			for _, got := range elementTexts(t, out, tc.archetype, tc.element) {
				if got != tc.element {
					t.Errorf("ExampleFill: %s = %q, want the ELEMENT's name", tc.element, got)
				}
			}
		})
	}
}

// TestREQ107_EqualSeedsGiveEqualRoots: two RandomFill calls with sources
// of one seed give the same instance, and a third with another seed a
// different one, on the reference PERSON and GROUP templates.
//
// Covers REQ-107
func TestREQ107_EqualSeedsGiveEqualRoots(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"openEHR-DEMOGRAPHIC-PERSON.t_patient.v1.0.0", "openEHR-DEMOGRAPHIC-GROUP.t_group.v1.0.0"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			c := referenceTemplate(t, id)
			generate := func(seed uint64) []byte {
				opts := randomOptions(instance.Large, seed)
				opts.UIDSource = instance.UIDsFrom(mrand.NewPCG(seed, 9))
				out, err := instance.Generate(t.Context(), c, opts)
				if err != nil {
					t.Fatalf("Generate with seed %d: %v", seed, err)
				}
				data, err := canjson.Marshal(out)
				if err != nil {
					t.Fatalf("canjson.Marshal: %v", err)
				}
				return data
			}
			first, second := generate(11), generate(11)
			if !bytes.Equal(first, second) {
				t.Errorf("two calls with seed 11 differ: %s", firstJSONDifference(decodeJSON(t, first), decodeJSON(t, second), ""))
			}
			if bytes.Equal(first, generate(12)) {
				t.Error("seeds 11 and 12 give the same instance, want values that differ")
			}
		})
	}
}

// dateCase is an ELEMENT's date value for TestREQ107_DateTakesTheKindItsNameGives.
type dateCase struct {
	name  string
	value string
	// rmType is DV_DATE or DV_DATE_TIME; layout is the form the value is
	// written in under RandomFill.
	rmType, layout string
}

var dateValues = []dateCase{
	{name: "DV_DATE left silent", value: optNode("DV_DATE", ""), rmType: "DV_DATE", layout: time.DateOnly},
	{name: "DV_DATE_TIME left silent", value: optNode("DV_DATE_TIME", ""), rmType: "DV_DATE_TIME", layout: time.RFC3339},
	{
		name:   "C_DATE with no range",
		value:  optNode("DV_DATE", "", optSingle("value", optPrimitive("DATE", "C_DATE", "<pattern>yyyy-mm-dd</pattern>"))),
		rmType: "DV_DATE", layout: time.DateOnly,
	},
	{
		name:   "C_DATE with no range and no day",
		value:  optNode("DV_DATE", "", optSingle("value", optPrimitive("DATE", "C_DATE", "<pattern>yyyy-mm-XX</pattern>"))),
		rmType: "DV_DATE", layout: "2006-01",
	},
	{
		name:   "C_DATE with no range and only a year",
		value:  optNode("DV_DATE", "", optSingle("value", optPrimitive("DATE", "C_DATE", "<pattern>yyyy-XX-XX</pattern>"))),
		rmType: "DV_DATE", layout: "2006",
	},
	{
		name:   "C_DATE_TIME with no range",
		value:  optNode("DV_DATE_TIME", "", optSingle("value", optPrimitive("DATE_TIME", "C_DATE_TIME", "<pattern>yyyy-mm-ddTHH:MM:SS</pattern>"))),
		rmType: "DV_DATE_TIME", layout: time.RFC3339,
	},
}

// dateValue returns the value of the DV_DATE or DV_DATE_TIME the one
// ELEMENT under the CLUSTER root out holds.
func dateValue(t *testing.T, out any, rmType string) string {
	t.Helper()
	if rmType == "DV_DATE" {
		return commentValue[*rm.DVDate](t, out).Value
	}
	return commentValue[*rm.DVDateTime](t, out).Value
}

// TestREQ107_DateTakesTheKindItsNameGives: under RandomFill the open date
// of an ELEMENT whose name gives a kind of date, a DV_DATE or DV_DATE_TIME
// with no primitive constraint or under a C_DATE or C_DATE_TIME with no
// range, takes a date of that kind counted from Options.Now: a birth date
// 15 to 95 years before it, a death date and a past date before it, a
// future date after it. A DV_DATE_TIME is that date at the clock time of
// Now, in UTC, RFC 3339, and a pattern picks the form, so a pattern with
// no day gives the year and month, and one with no month the year; such a
// form lies before or after Now at its own precision, not in Now's month
// or year. ExampleFill writes what it did: the
// sentinel 2020-01-01, Now, or the constraint's example. The output
// validates.
//
// Covers REQ-107
func TestREQ107_DateTakesTheKindItsNameGives(t *testing.T) {
	t.Parallel()
	now := defaultsNow
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	month := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC) }
	year := func(t time.Time) time.Time { return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC) }
	kinds := []struct {
		name  string
		about string
		// within reports whether got, cut to the precision cut gives, lies
		// in the kind's window.
		within func(got time.Time, cut func(time.Time) time.Time) bool
	}{
		{
			name:  "Date of birth",
			about: "15 to 95 years before Now",
			within: func(got time.Time, cut func(time.Time) time.Time) bool {
				return !got.Before(cut(now.AddDate(-95, 0, 0))) && !got.After(cut(now.AddDate(-15, 0, 0)))
			},
		},
		{
			name:   "Date of death",
			about:  "before Now",
			within: func(got time.Time, cut func(time.Time) time.Time) bool { return got.Before(cut(now)) },
		},
		{
			name:   "Date of onset",
			about:  "before Now",
			within: func(got time.Time, cut func(time.Time) time.Time) bool { return got.Before(cut(now)) },
		},
		{
			name:   "Expiry date",
			about:  "after Now",
			within: func(got time.Time, cut func(time.Time) time.Time) bool { return got.After(cut(now)) },
		},
	}
	for _, kind := range kinds {
		for _, dc := range dateValues {
			t.Run(kind.name+"/"+dc.name, func(t *testing.T) {
				t.Parallel()
				c := compileOPTText(t, optNamedValue(kind.name, dc.value), true)
				// A form with fewer fields is compared with Now at its own
				// precision.
				cut := day
				switch dc.layout {
				case "2006-01":
					cut = month
				case "2006":
					cut = year
				}
				for seed := range uint64(semanticSeeds) {
					out, err := instance.Generate(t.Context(), c, randomOptions(instance.Medium, seed))
					if err != nil {
						t.Fatalf("Generate with seed %d: %v", seed, err)
					}
					got := dateValue(t, out, dc.rmType)
					parsed, err := time.Parse(dc.layout, got)
					if err != nil {
						t.Fatalf("seed %d: %s value %q is not written as %q: %v", seed, dc.rmType, got, dc.layout, err)
					}
					if dc.rmType == "DV_DATE_TIME" && parsed.Format("15:04:05") != now.Format("15:04:05") {
						t.Errorf("seed %d: %s value %q, want the clock time of Now %s", seed, dc.rmType, got, now.Format("15:04:05"))
					}
					if !kind.within(cut(parsed), cut) {
						t.Errorf("seed %d: %s value %q, want a date %s (%s)", seed, kind.name, got, kind.about, now.Format(time.RFC3339))
					}
					checkValid(t, out, c)
				}
				out, err := instance.Generate(t.Context(), c, instance.Options{Now: now})
				if err != nil {
					t.Fatalf("Generate under ExampleFill: %v", err)
				}
				got, want := dateValue(t, out, dc.rmType), exampleDate(dc)
				if got != want {
					t.Errorf("ExampleFill: %s value %q, want %q as before", dc.rmType, got, want)
				}
			})
		}
	}
}

// exampleDate is the value ExampleFill gives the date of dc: the sentinel
// 2020-01-01 for a DV_DATE, Now for a DV_DATE_TIME, and the constraint's
// example under a C_DATE or C_DATE_TIME.
func exampleDate(dc dateCase) string {
	switch dc.name {
	case "DV_DATE left silent":
		return "2020-01-01"
	case "DV_DATE_TIME left silent":
		return defaultsNow.Format(time.RFC3339)
	case "C_DATE with no range":
		return "2020-01-01"
	case "C_DATE with no range and no day":
		return "2020-01"
	case "C_DATE with no range and only a year":
		return "2020"
	}
	return "2020-01-01T12:00:00Z"
}

// TestREQ107_RangedDateKeepsItsDraw: a C_DATE with a range keeps the value
// RandomFill draws under any range, the constraint's example, though the
// ELEMENT is named Date of birth and the range admits every birth date;
// so the value stays in the range.
//
// Covers REQ-107
func TestREQ107_RangedDateKeepsItsDraw(t *testing.T) {
	t.Parallel()
	ranged := optNode("DV_DATE", "", optSingle("value", optPrimitive("DATE", "C_DATE",
		"<pattern>yyyy-mm-dd</pattern><range><lower_included>true</lower_included><upper_included>true</upper_included>"+
			"<lower_unbounded>false</lower_unbounded><upper_unbounded>false</upper_unbounded>"+
			"<lower>1900-01-01</lower><upper>2010-12-31</upper></range>")))
	c := compileOPTText(t, optNamedValue("Date of birth", ranged), true)
	example, err := instance.Generate(t.Context(), c, instance.Options{Now: defaultsNow})
	if err != nil {
		t.Fatalf("Generate under ExampleFill: %v", err)
	}
	want := commentValue[*rm.DVDate](t, example).Value
	for seed := range uint64(semanticSeeds) {
		out, err := instance.Generate(t.Context(), c, randomOptions(instance.Medium, seed))
		if err != nil {
			t.Fatalf("Generate with seed %d: %v", seed, err)
		}
		if got := commentValue[*rm.DVDate](t, out).Value; got != want {
			t.Errorf("seed %d: DV_DATE.value = %q, want the ranged C_DATE's own draw %q", seed, got, want)
		}
		if got := commentValue[*rm.DVDate](t, out).Value; got < "1900-01-01" || got > "2010-12-31" {
			t.Errorf("seed %d: DV_DATE.value = %q, want a date in the range 1900-01-01 to 2010-12-31", seed, got)
		}
		checkValid(t, out, c)
	}
}

// TestGenerateConcurrentRandomFillCallersClassifyAlike: callers that run
// Generate under RandomFill at once, each with a source of one seed, on a
// template whose ELEMENT names they classify and cache together, each get
// the instance a lone call gives. Run it under the race detector.
//
// Covers REQ-107
func TestGenerateConcurrentRandomFillCallersClassifyAlike(t *testing.T) {
	t.Parallel()
	c := referenceTemplate(t, "openEHR-DEMOGRAPHIC-PERSON.t_patient.v1.0.0")
	generate := func() ([]byte, error) {
		opts := randomOptions(instance.Large, 3)
		opts.UIDSource = instance.UIDsFrom(mrand.NewPCG(3, 9))
		out, err := instance.Generate(t.Context(), c, opts)
		if err != nil {
			return nil, err
		}
		return canjson.Marshal(out)
	}
	const callers = 8
	got := make([][]byte, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			<-start
			got[i], errs[i] = generate()
		})
	}
	close(start)
	wg.Wait()
	want, err := generate()
	if err != nil {
		t.Fatalf("Generate alone: %v", err)
	}
	for i := range callers {
		if errs[i] != nil {
			t.Errorf("caller %d: Generate: %v", i, errs[i])
			continue
		}
		if !bytes.Equal(got[i], want) {
			t.Errorf("caller %d differs from a lone call: %s", i, firstJSONDifference(decodeJSON(t, got[i]), decodeJSON(t, want), ""))
		}
	}
}

// TestREQ107_DemographicTemplatesValidateUnderRandomFill: every reference
// demographic template generates under RandomFill, Medium and Large, to an
// instance the RM floor and the template validator pass.
//
// Covers REQ-107
func TestREQ107_DemographicTemplatesValidateUnderRandomFill(t *testing.T) {
	t.Parallel()
	ids := []string{
		"openEHR-DEMOGRAPHIC-PERSON.t_patient.v1.0.0", "openEHR-DEMOGRAPHIC-PERSON.t_care_provider.v1.0.0", "openEHR-DEMOGRAPHIC-GROUP.t_group.v1.0.0", "openEHR-DEMOGRAPHIC-GROUP.t_care_team.v1.0.0",
		"openEHR-DEMOGRAPHIC-ORGANISATION.t_organisation.v1.0.0", "openEHR-DEMOGRAPHIC-ROLE.t_role.v1.0.0", "openEHR-DEMOGRAPHIC-AGENT.t_agent.v1.0.0",
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			c := referenceTemplate(t, id)
			for _, policy := range []instance.Policy{instance.Medium, instance.Large} {
				for seed := range uint64(5) {
					t.Run(fmt.Sprintf("%v/%d", policy, seed), func(t *testing.T) {
						out, err := instance.Generate(t.Context(), c, randomOptions(policy, seed))
						if err != nil {
							t.Fatalf("Generate: %v", err)
						}
						checkValid(t, out, c)
					})
				}
			}
		})
	}
}

// TestREQ107_DateWithANormalRangeKeepsItsValue: a DV_DATE or a
// DV_DATE_TIME that carries a normal range and a normal status keeps the
// value the walk settled against them, though its ELEMENT is named Date of
// birth, so the status still says where the value lies (RM
// Normal_range_and_status_consistency): here the one value its normal
// range holds, with the status N.
//
// Covers REQ-107
func TestREQ107_DateWithANormalRangeKeepsItsValue(t *testing.T) {
	t.Parallel()
	cases := []struct{ rmType, primitive, item, pattern string }{
		{rmType: "DV_DATE", primitive: "DATE", item: "C_DATE", pattern: "YYYY-MM-DD"},
		{rmType: "DV_DATE_TIME", primitive: "DATE_TIME", item: "C_DATE_TIME", pattern: "YYYY-MM-DDTHH:MM:SS"},
	}
	for _, tc := range cases {
		t.Run(tc.rmType, func(t *testing.T) {
			t.Parallel()
			date := optNode(tc.rmType, "", optSingle("value", optPrimitive(tc.primitive, tc.item, "<pattern>"+tc.pattern+"</pattern>")),
				normalRangeOver(tc.rmType, optNode(tc.rmType, ""), optNode(tc.rmType, "")), normalStatus("N"))
			c := compileOPTText(t, optNamedValue("Date of birth", date), true)
			for seed := range uint64(semanticSeeds) {
				out, doc := generateWithJSON(t, c, randomOptions(instance.Medium, seed))
				value := doc.(map[string]any)["items"].([]any)[0].(map[string]any)["value"].(map[string]any)
				lower := value["normal_range"].(map[string]any)["lower"].(map[string]any)["value"]
				if value["value"] != lower {
					t.Errorf("seed %d: %s.value = %v, want %v, the one value its normal range holds with the status N", seed, tc.rmType, value["value"], lower)
				}
				checkValid(t, out, c)
			}
		})
	}
}
