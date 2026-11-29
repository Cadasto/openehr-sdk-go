package instance

import (
	mrand "math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Covers REQ-107
func TestClassifyName_corpusNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, context string
		want          valueKind
	}{
		// Demographic.
		{name: "Full name", want: kindPersonName},
		{name: "Given name", want: kindGivenName},
		{name: "Voornaam", want: kindGivenName},
		{name: "Family name", want: kindFamilyName},
		{name: "Achternaam", want: kindFamilyName},
		{name: "Birth name", want: kindFamilyName},
		{name: "Name", context: "PERSON", want: kindPersonName},
		{name: "Name", context: "ORGANISATION", want: kindOrganisationName},
		{name: "Name", context: "GROUP", want: kindGroupName},
		{name: "Name", context: "ROLE", want: kindRoleName},
		{name: "Name", context: "AGENT", want: kindDeviceName},
		{name: "Naam", context: "PERSON", want: kindPersonName},
		{name: "Name of Organisation", want: kindOrganisationName},
		{name: "GP Practice name", want: kindOrganisationName},
		{name: "Carer name", want: kindPersonName},
		{name: "Family member name", want: kindPersonName},
		{name: "Contact person's name", want: kindPersonName},
		{name: "Alias", want: kindPseudonym},
		{name: "Title", want: kindPersonTitle},
		{name: "Suffix", want: kindNameSuffix},
		{name: "Team name", want: kindCareTeamName},
		{name: "Group name", want: kindGroupName},
		{name: "Role in organisation", want: kindRoleName},
		{name: "Relationship to subject", want: kindRelationship},
		{name: "Qualification", want: kindQualification},
		{name: "Address line", want: kindAddressLine},
		{name: "Huisnummer", want: kindHouseNumber},
		{name: "City/Town", want: kindCity},
		{name: "Stadt", want: kindCity},
		{name: "District/County", want: kindDistrict},
		{name: "State/Territory/Province", want: kindState},
		{name: "Bundesland / Region", want: kindState},
		{name: "Postal code", want: kindPostalCode},
		{name: "Country", want: kindCountry},
		{name: "Land", want: kindCountry},
		{name: "Geboorteland", want: kindCountry},
		{name: "Carer telephone", want: kindPhone},
		{name: "GP email", want: kindEmail},
		{name: "Map URL", want: kindURL},
		{name: "Report ID", want: kindIdentifier},
		{name: "Qualification identifier", want: kindIdentifier},

		// Generic.
		{name: "Comment", want: kindNote},
		{name: "Kommentar", want: kindNote},
		{name: "Opmerking", want: kindNote},
		{name: "Toelichting", want: kindNote},
		{name: "Annotatie", want: kindNote},
		{name: "Description", want: kindNote},
		{name: "Beschreibung", want: kindNote},
		{name: "Reaction comment", want: kindNote},
		{name: "Serial number", want: kindSerialNumber},
		{name: "Batch/Lot number", want: kindBatchNumber},
		{name: "Catalogue number", want: kindCatalogueNumber},
		{name: "Model number", want: kindModel},
		{name: "Software version", want: kindVersion},
		{name: "Manufacturer", want: kindManufacturer},
		{name: "Device name", want: kindDeviceName},

		// Clinical.
		{name: "Medication item", want: kindMedication},
		{name: "Name des Medikaments", want: kindMedication},
		{name: "Dose directions description", want: kindDoseDirection},
		{name: "Dose unit", want: kindUnit},
		{name: "Immunisation name", want: kindVaccine},
		{name: "Procedure name", want: kindProcedure},
		{name: "Problem/Diagnosis name", want: kindDiagnosis},
		{name: "Name des Problems/ der Diagnose", want: kindDiagnosis},
		{name: "Hauptdiagnose", want: kindDiagnosis},
		{name: "Bezeichnung des Symptoms oder Anzeichens.", want: kindSymptom},
		{name: "Test name", want: kindLabTest},
		{name: "Test result name", want: kindLabTest},
		{name: "Body site", want: kindBodySite},
		{name: "Location of measurement", want: kindBodySite},
		{name: "Laboratory test", want: kindLabTest},
		{name: "Name der Körperstelle", want: kindBodySite},
		{name: "Specimen type", want: kindSpecimen},
		{name: "Causative agent", want: kindCausativeAgent},
		{name: "Nebenwirkungen auslösende Substanz/Allergen", want: kindCausativeAgent},
		{name: "Manifestation", want: kindManifestation},
		{name: "Route", want: kindRoute},
		{name: "Reason for request", want: kindClinicalReason},
		{name: "Clinical indication", want: kindClinicalReason},
		{name: "Indicatie", want: kindClinicalReason}, //nolint:misspell // Dutch
		{name: "Specialty", want: kindSpecialty},

		// Dates.
		{name: "Date of birth", want: kindBirthDate},
		{name: "Geboortedatum", want: kindBirthDate},
		{name: "Geburtsdatum", want: kindBirthDate},
		{name: "Date of death", want: kindDeathDate},
		{name: "Date and time of death", want: kindDeathDate},
		{name: "Todesdatum", want: kindDeathDate},
		{name: "Date/time of onset", want: kindPastDate},
		{name: "Date/time clinically recognised", want: kindPastDate},
		{name: "Last updated", want: kindPastDate},
		{name: "Zuletzt aktualisiert", want: kindPastDate},
		{name: "Datetime collected", want: kindPastDate},
		{name: "Date of manufacture", want: kindPastDate},
		{name: "Date of expiry", want: kindFutureDate},
		{name: "Dispensing expiry date", want: kindFutureDate},
		{name: "Proposed Target Date", want: kindFutureDate},

		// Names that say nothing the classifier knows.
		{name: "Purpose", want: kindNone},
		{name: "Type", want: kindNone},
		{name: "Value", want: kindNone},
		{name: "Status", want: kindNone},
		{name: "Characteristic", want: kindNone},
		{name: "extraveld1", want: kindNone},
		{name: "labresult", want: kindNone},
		{name: "test123", want: kindNone},
		{name: "Date", want: kindNone},
		{name: "Address type", want: kindNone},
		{name: "Kind of group", context: "GROUP", want: kindNone},
		{name: "Age at onset", want: kindNone},
		{name: "Blood group", want: kindNone},
		{name: "Diagnostic certainty", want: kindNone},
		{name: "Location of CPR documentation", want: kindNone},
		{name: "Responsible laboratory", want: kindNone},
		{name: "Name", want: kindNone},
		{name: "Name", context: "COMPOSITION", want: kindNone},
		{name: "Naam", context: "OBSERVATION", want: kindNone},
		{name: "", want: kindNone},
	}
	for _, tc := range tests {
		t.Run(tc.name+"/"+tc.context, func(t *testing.T) {
			t.Parallel()
			if got := classifyName(tc.name, tc.context); got != tc.want {
				t.Errorf("classifyName(%q, %q) = %v, want %v", tc.name, tc.context, got, tc.want)
			}
		})
	}
}

// TestEnterRoot_partyKeepsItsContext: an archetype root of a party type
// sets the context an ELEMENT's name is read in, and so does a root whose
// archetype id's concept names a party class, in any case: person or
// person_…, organisation, organization or either with _…, group or group_…,
// role or role_…. Any other root inside a party keeps the party's context,
// and outside one sets its own RM type.
//
// Covers REQ-107
func TestEnterRoot_partyKeepsItsContext(t *testing.T) {
	t.Parallel()
	tests := []struct{ outer, root, archetype, want string }{
		{outer: "", root: "PERSON", archetype: "openEHR-DEMOGRAPHIC-PERSON.person.v0", want: "PERSON"},
		{outer: "PERSON", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.address.v1", want: "PERSON"},
		{outer: "ORGANISATION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.address.v1", want: "ORGANISATION"},
		{outer: "PERSON", root: "ROLE", archetype: "openEHR-DEMOGRAPHIC-ROLE.generic_role.v1", want: "ROLE"},
		{outer: "GROUP", root: "PARTY_RELATIONSHIP", archetype: "openEHR-DEMOGRAPHIC-PARTY_RELATIONSHIP.party_membership.v1", want: "GROUP"},
		{outer: "", root: "COMPOSITION", archetype: "openEHR-EHR-COMPOSITION.encounter.v1", want: "COMPOSITION"},
		{outer: "COMPOSITION", root: "OBSERVATION", archetype: "openEHR-EHR-OBSERVATION.blood_pressure.v2", want: "OBSERVATION"},
		{outer: "OBSERVATION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.anatomical_location.v1", want: "CLUSTER"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "", want: "CLUSTER"},
		// A concept that names a party class sets the context wherever
		// the root is.
		{outer: "PERSON", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.person.v1", want: "PERSON"},
		{outer: "ORGANISATION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.person.v1", want: "PERSON"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.person.v1", want: "PERSON"},
		{outer: "", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.Person_Name.v1", want: "PERSON"},
		{outer: "OBSERVATION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.person_details.v1.0.0", want: "PERSON"},
		// An ADL 1.4 specialised concept, the parent's and a - before
		// the specialisation's.
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.person-patient.v1", want: "PERSON"},
		{outer: "PERSON", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.organisation-provider.v1", want: "ORGANISATION"},
		{outer: "PERSON", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.organisation.v1", want: "ORGANISATION"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.organization.v1", want: "ORGANISATION"},
		{outer: "", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.ORGANIZATION_details.v1", want: "ORGANISATION"},
		{outer: "PERSON", root: "PARTY_IDENTITY", archetype: "openEHR-DEMOGRAPHIC-PARTY_IDENTITY.organisation_name.v0", want: "ORGANISATION"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.group.v1", want: "GROUP"},
		{outer: "PERSON", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.group_details.v1", want: "GROUP"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.role.v1", want: "ROLE"},
		{outer: "PERSON", root: "PARTY_RELATIONSHIP", archetype: "openEHR-DEMOGRAPHIC-PARTY_RELATIONSHIP.role_assignment.v1", want: "ROLE"},
		// A party root keeps its own type whatever its concept says.
		{outer: "", root: "ROLE", archetype: "openEHR-DEMOGRAPHIC-ROLE.person_role.v1", want: "ROLE"},
		{outer: "", root: "AGENT", archetype: "openEHR-DEMOGRAPHIC-AGENT.organisation_agent.v1", want: "AGENT"},
		// A concept that only starts with a party's word, or names
		// something else, does not.
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.personal_history.v1", want: "CLUSTER"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.personal-history.v1", want: "CLUSTER"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.grouping.v1", want: "CLUSTER"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.device.v1", want: "CLUSTER"},
		{outer: "PERSON", root: "CLUSTER", archetype: "openEHR-EHR-CLUSTER.personal_history.v1", want: "PERSON"},
		{outer: "COMPOSITION", root: "CLUSTER", archetype: "person", want: "CLUSTER"},
	}
	for _, tc := range tests {
		if got := enterRoot(tc.outer, tc.root, tc.archetype); got != tc.want {
			t.Errorf("enterRoot(%q, %q, %q) = %q, want %q", tc.outer, tc.root, tc.archetype, got, tc.want)
		}
	}
}

// Covers REQ-107
func TestClassifyName_normalises(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{in: "Date/time of onset", want: "date time of onset"},
		{in: "  Körperstelle ", want: "korperstelle"},
		{in: "Straße", want: "strasse"},
		{in: "Créée-è_ë ï", want: "creee e e i"},
		{in: "Contact person's name", want: "contact person s name"},
		{in: "///", want: ""},
	}
	for _, tc := range tests {
		if got := normaliseName(tc.in); got != tc.want {
			t.Errorf("normaliseName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Covers REQ-107
func TestSemanticText_everyTextKindDraws(t *testing.T) {
	t.Parallel()
	s := newSampler(mrand.NewPCG(3, 4))
	for k := range kindSentinel {
		if kindNames[k] == "" {
			t.Errorf("kind %d has no name in kindNames", k)
		}
		_, ok := s.semanticText(k, "x")
		if want := k != kindNone && !k.isDate(); ok != want {
			t.Errorf("semanticText(%v) ok = %v, want %v", k, ok, want)
		}
	}
}

// semanticPools names every pool semanticText draws from.
var semanticPools = map[string][]string{
	"givenNames":        givenNames,
	"familyNames":       familyNames,
	"pseudonyms":        pseudonyms,
	"personTitles":      personTitles,
	"nameSuffixes":      nameSuffixes,
	"groupNames":        groupNames,
	"careTeamNames":     careTeamNames,
	"organisationNames": organisationNames,
	"roleNames":         roleNames,
	"streets":           streets,
	"cities":            cities,
	"districts":         districts,
	"states":            states,
	"countries":         countries,
	"urlPaths":          urlPaths,
	"qualifications":    qualifications,
	"relationships":     relationships,
	"notes":             notes,
	"models":            models,
	"manufacturers":     manufacturers,
	"deviceNames":       deviceNames,
	"medications":       medications,
	"doseDirections":    doseDirections,
	"routes":            routes,
	"procedures":        procedures,
	"diagnoses":         diagnoses,
	"symptoms":          symptoms,
	"labTests":          labTests,
	"bodySites":         bodySites,
	"specimens":         specimens,
	"causativeAgents":   causativeAgents,
	"manifestations":    manifestations,
	"vaccines":          vaccines,
	"clinicalReasons":   clinicalReasons,
	"specialties":       specialties,
	"units":             units,
}

// Covers REQ-107
func TestSemanticText_poolsAreValidText(t *testing.T) {
	t.Parallel()
	for name, pool := range semanticPools {
		if len(pool) < 10 {
			t.Errorf("pool %s has %d entries, want at least 10", name, len(pool))
		}
		for i, v := range pool {
			if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n") {
				t.Errorf("pool %s entry %d = %q: empty, or holds CR or LF", name, i, v)
			}
		}
	}
	// The built values too, over many draws.
	s := newSampler(mrand.NewPCG(5, 6))
	for k := range kindBirthDate {
		if k == kindNone {
			continue
		}
		for range 200 {
			v, _ := s.semanticText(k, "x")
			if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n") {
				t.Fatalf("semanticText(%v) = %q: empty, or holds CR or LF", k, v)
			}
		}
	}
}

// Covers REQ-107
func TestSemantic_reproducible(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)
	draw := func() []string {
		s := newSampler(mrand.NewPCG(1, 2))
		var out []string
		for k := range kindSentinel {
			v, _ := s.semanticText(k, "Name")
			d, _ := s.semanticDate(k, now)
			out = append(out, v, d.Format(time.DateOnly))
		}
		return append(out, s.fallbackText("Purpose"), s.identifier())
	}
	a, b := draw(), draw()
	for i := range a {
		if a[i] != b[i] {
			t.Errorf("draw %d: %q then %q from one seed, want equal", i, a[i], b[i])
		}
	}
}

// Covers REQ-107
func TestSemanticDate_windows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)
	tests := []struct {
		kind     valueKind
		from, to time.Time
	}{
		{kind: kindBirthDate, from: now.AddDate(-95, 0, 0), to: now.AddDate(-15, 0, 0)},
		{kind: kindDeathDate, from: now.AddDate(0, 0, -1825), to: now.AddDate(0, 0, -1)},
		{kind: kindPastDate, from: now.AddDate(0, 0, -730), to: now.AddDate(0, 0, -1)},
		{kind: kindFutureDate, from: now.AddDate(0, 0, 1), to: now.AddDate(0, 0, 1095)},
	}
	for _, tc := range tests {
		t.Run(tc.kind.String(), func(t *testing.T) {
			t.Parallel()
			for seed := range uint64(2000) {
				s := newSampler(mrand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
				got, ok := s.semanticDate(tc.kind, now)
				if !ok {
					t.Fatalf("semanticDate(%v) ok = false, want true", tc.kind)
				}
				if got.Before(tc.from) || got.After(tc.to) {
					t.Fatalf("seed %d: semanticDate(%v, %v) = %v, want within [%v, %v]",
						seed, tc.kind, now, got, tc.from, tc.to)
				}
				if got.Hour() != now.Hour() || got.Minute() != now.Minute() {
					t.Fatalf("seed %d: semanticDate(%v) = %v, want whole days from %v", seed, tc.kind, got, now)
				}
			}
		})
	}
	for _, k := range []valueKind{kindNone, kindPersonName, kindNote} {
		if _, ok := newSampler(nil).semanticDate(k, now); ok {
			t.Errorf("semanticDate(%v) ok = true, want false", k)
		}
	}
}

// TestDateForms_reducedFormStaysOnItsSide: a form of a drawn date with
// fewer fields lies strictly before Now written in the same layout for a
// birth, death or past date, and strictly after it for a future date; a
// drawn date in Now's own month or year moves one month or one year
// further, and a DV_DATE_TIME's date, in UTC, one day further.
//
// Covers REQ-107
func TestDateForms_reducedFormStaysOnItsSide(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)
	monthEnd := time.Date(2026, 3, 31, 23, 30, 0, 0, time.UTC)
	tests := []struct {
		name  string
		kind  valueKind
		drawn time.Time
		now   time.Time // the zero time: now
		date  bool      // dateForms, else dateTimeForms
		want  []string
	}{
		{
			name: "past date in Now's month", kind: kindPastDate, drawn: now.AddDate(0, 0, -1), date: true,
			want: []string{"2026-03-14", "2026-02", "2025"},
		},
		{
			// A month back from the 30th, not the 2nd of the same month
			// AddDate would normalise the 30th of February to.
			name: "past date in Now's month, late in it", kind: kindPastDate, drawn: time.Date(2026, 3, 30, 10, 30, 0, 0, time.UTC),
			now: time.Date(2026, 3, 31, 10, 30, 0, 0, time.UTC), date: true,
			want: []string{"2026-03-30", "2026-02", "2025"},
		},
		{
			name: "death date in Now's year", kind: kindDeathDate, drawn: time.Date(2026, 1, 20, 10, 30, 0, 0, time.UTC), date: true,
			want: []string{"2026-01-20", "2026-01", "2025"},
		},
		{
			name: "future date in Now's month", kind: kindFutureDate, drawn: now.AddDate(0, 0, 5), date: true,
			want: []string{"2026-03-20", "2026-04", "2027"},
		},
		{
			name: "future date in Now's year", kind: kindFutureDate, drawn: time.Date(2026, 8, 31, 10, 30, 0, 0, time.UTC), date: true,
			want: []string{"2026-08-31", "2026-08", "2027"},
		},
		{
			name: "past date a year back", kind: kindPastDate, drawn: time.Date(2025, 2, 28, 10, 30, 0, 0, time.UTC), date: true,
			want: []string{"2025-02-28", "2025-02", "2025"},
		},
		{
			name: "birth date", kind: kindBirthDate, drawn: now.AddDate(-15, 0, 0), date: true,
			want: []string{"2011-03-15", "2011-03", "2011"},
		},
		{
			// 23 hours back, as a day where the clock changes gives: the
			// same date in UTC as Now's.
			name: "date-time past date on Now's UTC date", kind: kindPastDate, drawn: monthEnd.Add(-23 * time.Hour), now: monthEnd,
			want: []string{
				"2026-03-31T00:30:00Z", "2026-03-31T00:30:00", "2026-03-31T00:30Z", "2026-03-31T00:30",
				"2026-03-31T00Z", "2026-03-31T00", "2026-03-30", "2026-02", "2025",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			at := now
			if !tc.now.IsZero() {
				at = tc.now
			}
			var got []string
			if tc.date {
				got = dateForms(tc.drawn, at, tc.kind)
			} else {
				got = dateTimeForms(tc.drawn, at, tc.kind)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("forms of %v (%v) at Now %v = %q, want %q", tc.drawn, tc.kind, at, got, tc.want)
			}
		})
	}
}

// Covers REQ-107
func TestSemantic_fallbackAndIdentifier(t *testing.T) {
	t.Parallel()
	s := newSampler(mrand.NewPCG(7, 8))
	for range 500 {
		fb := s.fallbackText("Purpose")
		rest, ok := strings.CutPrefix(fb, "Purpose ")
		if !ok || rest == "" || len(rest) > 4 || strings.Trim(rest, "0123456789") != "" || rest[0] == '0' {
			t.Fatalf("fallbackText(%q) = %q, want the name and a number from 1 to 9999", "Purpose", fb)
		}
		id := s.identifier()
		digits, ok := strings.CutPrefix(id, "ID-")
		if !ok || len(digits) != 6 || strings.Trim(digits, "0123456789") != "" || digits == "000000" {
			t.Fatalf("identifier() = %q, want ID- and six digits from 000001 to 999999", id)
		}
	}
}

// TestClassifyCached_answersAsClassifyNameAndStaysBounded: classifyCached
// answers as classifyName does, per context, with no allocation where it
// holds the name, and holds no more than classifyCacheSize names however
// many it meets. It fills the shared cache, so it does not run in parallel,
// and it empties the cache when it ends, so a later test that caches names,
// such as TestGenerateConcurrentRandomFillCallersClassifyAlike, still
// writes to it.
//
// Covers REQ-107
func TestClassifyCached_answersAsClassifyNameAndStaysBounded(t *testing.T) {
	t.Cleanup(func() {
		classified.Lock()
		clear(classified.kinds)
		classified.Unlock()
	})
	want := classifyName("Name", "GROUP")
	if got := classifyCached("Name", "GROUP"); got != want {
		t.Fatalf("classifyCached(Name, GROUP) = %v, want %v", got, want)
	}
	if got := classifyCached("Name", "PERSON"); got != classifyName("Name", "PERSON") {
		t.Fatalf("classifyCached(Name, PERSON) = %v, want the PERSON reading %v, not the GROUP one cached first", got, classifyName("Name", "PERSON"))
	}
	if allocs := testing.AllocsPerRun(100, func() { classifyCached("Name", "GROUP") }); allocs != 0 {
		t.Errorf("classifyCached of a cached name allocates %v times, want 0", allocs)
	}
	for i := range classifyCacheSize + 100 {
		name := "Zorblat " + strconv.Itoa(i)
		if got, want := classifyCached(name, "PERSON"), classifyName(name, "PERSON"); got != want {
			t.Fatalf("classifyCached(%q) = %v, want %v", name, got, want)
		}
	}
	classified.RLock()
	held := len(classified.kinds)
	classified.RUnlock()
	if held > classifyCacheSize {
		t.Errorf("the cache holds %d names, want at most %d", held, classifyCacheSize)
	}
	if got := classifyCached("Date of birth", "PERSON"); got != kindBirthDate {
		t.Errorf("classifyCached(Date of birth) on a full cache = %v, want %v", got, kindBirthDate)
	}
	// A miss on a full cache answers while another reader holds the lock:
	// it never waits for the write lock, since there is no room to write.
	classified.RLock()
	done := make(chan valueKind, 1)
	go func() { done <- classifyCached("Date of death", "PERSON") }()
	select {
	case got := <-done:
		classified.RUnlock()
		if got != kindDeathDate {
			t.Errorf("classifyCached(Date of death) on a full cache = %v, want %v", got, kindDeathDate)
		}
	case <-time.After(5 * time.Second):
		classified.RUnlock()
		<-done
		t.Errorf("classifyCached of a new name on a full cache waited for the write lock, want it to answer under the read lock")
	}
}

// classifyBenchNames is a sample of corpus names for BenchmarkClassifyName.
var classifyBenchNames = []string{
	"Full name", "Date of birth", "Comment", "Name des Problems/ der Diagnose",
	"State/Territory/Province", "Purpose", "Batch/Lot number", "Dispensing expiry date",
}

func BenchmarkClassifyName(b *testing.B) {
	for b.Loop() {
		for _, n := range classifyBenchNames {
			classifyName(n, "PERSON")
		}
	}
}
