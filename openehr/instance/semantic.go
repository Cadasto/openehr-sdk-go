package instance

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// valueKind is what an ELEMENT's value means, read from the element's name:
// a person's given name, a city, a medication, a date of birth. RandomFill
// draws a plausible value of that kind where it knows one, and kindNone
// means it does not.
type valueKind uint8

const (
	kindNone valueKind = iota

	// Demographic kinds.
	kindGivenName
	kindFamilyName
	kindPersonName
	kindPseudonym
	kindPersonTitle
	kindNameSuffix
	kindGroupName
	kindCareTeamName
	kindOrganisationName
	kindRoleName
	kindAddressLine
	kindHouseNumber
	kindCity
	kindDistrict
	kindState
	kindPostalCode
	kindCountry
	kindPhone
	kindEmail
	kindURL
	kindQualification
	kindRelationship

	// Generic kinds.
	kindIdentifier
	kindNote
	kindSerialNumber
	kindBatchNumber
	kindCatalogueNumber
	kindModel
	kindVersion
	kindManufacturer
	kindDeviceName

	// Clinical kinds.
	kindMedication
	kindDoseDirection
	kindRoute
	kindProcedure
	kindDiagnosis
	kindSymptom
	kindLabTest
	kindBodySite
	kindSpecimen
	kindCausativeAgent
	kindManifestation
	kindVaccine
	kindClinicalReason
	kindSpecialty
	kindUnit

	// Date kinds, drawn by semanticDate. They stay last and together, so
	// isDate is a range check.
	kindBirthDate
	kindDeathDate
	kindPastDate
	kindFutureDate

	// kindSentinel is one past the last kind, the bound a test walks.
	kindSentinel
)

// kindNames names each kind, for test failures and debugging.
var kindNames = [kindSentinel]string{
	kindNone:             "none",
	kindGivenName:        "given name",
	kindFamilyName:       "family name",
	kindPersonName:       "person name",
	kindPseudonym:        "pseudonym",
	kindPersonTitle:      "person title",
	kindNameSuffix:       "name suffix",
	kindGroupName:        "group name",
	kindCareTeamName:     "care team name",
	kindOrganisationName: "organisation name",
	kindRoleName:         "role name",
	kindAddressLine:      "address line",
	kindHouseNumber:      "house number",
	kindCity:             "city",
	kindDistrict:         "district",
	kindState:            "state",
	kindPostalCode:       "postal code",
	kindCountry:          "country",
	kindPhone:            "phone",
	kindEmail:            "email",
	kindURL:              "url",
	kindQualification:    "qualification",
	kindRelationship:     "relationship",
	kindIdentifier:       "identifier",
	kindNote:             "note",
	kindSerialNumber:     "serial number",
	kindBatchNumber:      "batch number",
	kindCatalogueNumber:  "catalogue number",
	kindModel:            "model",
	kindVersion:          "version",
	kindManufacturer:     "manufacturer",
	kindDeviceName:       "device name",
	kindMedication:       "medication",
	kindDoseDirection:    "dose direction",
	kindRoute:            "route",
	kindProcedure:        "procedure",
	kindDiagnosis:        "diagnosis",
	kindSymptom:          "symptom",
	kindLabTest:          "lab test",
	kindBodySite:         "body site",
	kindSpecimen:         "specimen",
	kindCausativeAgent:   "causative agent",
	kindManifestation:    "manifestation",
	kindVaccine:          "vaccine",
	kindClinicalReason:   "clinical reason",
	kindSpecialty:        "specialty",
	kindUnit:             "unit",
	kindBirthDate:        "birth date",
	kindDeathDate:        "death date",
	kindPastDate:         "past date",
	kindFutureDate:       "future date",
}

func (k valueKind) String() string {
	if k < kindSentinel {
		return kindNames[k]
	}
	return "valueKind(" + strconv.Itoa(int(k)) + ")"
}

// isDate reports whether k is a date kind, one semanticDate draws.
func (k valueKind) isDate() bool {
	return k >= kindBirthDate && k < kindSentinel
}

// classifyName returns the kind of value an ELEMENT named name holds, or
// kindNone where the name says nothing it knows. context is the party
// class the nearest enclosing archetype root that is a party, or whose
// archetype's concept names one, gives (PERSON, ORGANISATION, GROUP, ROLE,
// AGENT), and otherwise the RM type of the nearest enclosing archetype root
// (COMPOSITION, an ENTRY type, CLUSTER…), in upper case, or "" (enterRoot).
// It is read only
// where the name alone is ambiguous: a bare "Name" or "Naam" is the
// person's, the organisation's, the group's or the role's name, or the
// device's in an AGENT, and kindNone elsewhere.
//
// The name is normalised (normaliseName), then looked up in a table of
// exact phrases, then matched against ordered keyword rules, the first
// rule that matches deciding, so "Date of birth" is a birth date and not
// any date. English, Dutch and German names are known.
func classifyName(name, context string) valueKind {
	norm := normaliseName(name)
	if norm == "" {
		return kindNone
	}
	if norm == "name" || norm == "naam" {
		return bareNameKind(context)
	}
	if k, ok := exactNameKinds[norm]; ok {
		return k
	}
	toks := strings.Fields(norm)
	for _, r := range nameRules {
		if r.matches(toks) {
			return r.kind
		}
	}
	return kindNone
}

// classifyKey is what a cached classification is filed under.
type classifyKey struct{ context, name string }

// classifyCacheSize is the most names classified holds. A name met past it
// is classified each time it is met, so a run over many templates cannot
// grow the cache without bound.
const classifyCacheSize = 4096

// classified caches classifyName across Generate calls: one name costs
// about as much to classify as a tenth of a small instance does to
// generate, and a template meets the same names on every call. Generate
// may run on several goroutines at once, so a lock guards it.
var classified = struct {
	sync.RWMutex
	kinds map[classifyKey]valueKind
}{kinds: make(map[classifyKey]valueKind)}

// classifyCached is classifyName, answered from classified where it holds
// the name under context. A name it does not hold is added only while
// there is room, and a full cache is never locked for writing.
func classifyCached(name, context string) valueKind {
	key := classifyKey{context: context, name: name}
	classified.RLock()
	k, ok := classified.kinds[key]
	full := len(classified.kinds) >= classifyCacheSize
	classified.RUnlock()
	if ok {
		return k
	}
	k = classifyName(name, context)
	if full {
		return k
	}
	classified.Lock()
	if len(classified.kinds) < classifyCacheSize {
		classified.kinds[key] = k
	}
	classified.Unlock()
	return k
}

// bareNameKind returns the kind of a bare "Name" read in context, the
// party class or RM type classifyName names.
func bareNameKind(context string) valueKind {
	switch context {
	case "PERSON":
		return kindPersonName
	case "ORGANISATION":
		return kindOrganisationName
	case "GROUP":
		return kindGroupName
	case "ROLE":
		return kindRoleName
	case "AGENT":
		return kindDeviceName
	}
	return kindNone
}

// foldedRunes are the accented letters normaliseName writes in ASCII.
var foldedRunes = map[rune]string{
	'ä': "a", 'á': "a", 'à': "a", 'â': "a",
	'ö': "o", 'ó': "o", 'ò': "o", 'ô': "o",
	'ü': "u", 'ú': "u", 'ù': "u", 'û': "u",
	'é': "e", 'è': "e", 'ë': "e", 'ê': "e",
	'ï': "i", 'í': "i", 'ì': "i", 'î': "i",
	'ß': "ss", 'ç': "c", 'ñ': "n",
}

// normaliseName lowercases name, writes the accented letters foldedRunes
// lists in ASCII, turns every run of other characters than letters and
// digits into one space, and trims it: "Date/time of onset" becomes
// "date time of onset" and "Körperstelle" "korperstelle".
func normaliseName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	gap := false
	write := func(s string) {
		if gap && b.Len() > 0 {
			b.WriteByte(' ')
		}
		gap = false
		b.WriteString(s)
	}
	for _, r := range strings.ToLower(name) {
		switch f, ok := foldedRunes[r]; {
		case ok:
			write(f)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			write(string(r))
		default:
			gap = true
		}
	}
	return b.String()
}

// namePattern is a phrase of normalised words matched against consecutive
// words of a name. Written with a leading "*", its first word matches the
// end of a word ("*datum" matches "geboortedatum"); with a trailing "*",
// its last word matches the start of one ("medikament*" matches
// "medikaments").
type namePattern struct {
	words                   []string
	suffixFirst, prefixLast bool
}

func parsePattern(spec string) namePattern {
	p := namePattern{}
	if rest, ok := strings.CutPrefix(spec, "*"); ok {
		p.suffixFirst, spec = true, rest
	}
	if rest, ok := strings.CutSuffix(spec, "*"); ok {
		p.prefixLast, spec = true, rest
	}
	p.words = strings.Fields(spec)
	return p
}

// matches reports whether p occurs in toks, the words of a normalised name.
func (p namePattern) matches(toks []string) bool {
	n := len(p.words)
	for i := 0; i+n <= len(toks); i++ {
		if p.matchesAt(toks[i : i+n]) {
			return true
		}
	}
	return false
}

func (p namePattern) matchesAt(toks []string) bool {
	last := len(p.words) - 1
	for j, w := range p.words {
		t := toks[j]
		var ok bool
		switch {
		case j == 0 && p.suffixFirst:
			ok = strings.HasSuffix(t, w)
		case j == last && p.prefixLast:
			ok = strings.HasPrefix(t, w)
		default:
			ok = t == w
		}
		if !ok {
			return false
		}
	}
	return true
}

// nameRule gives kind to a name one of its patterns matches, where the name
// also matches one of need, or need is empty.
type nameRule struct {
	kind     valueKind
	need     []namePattern
	patterns []namePattern
}

func (r nameRule) matches(toks []string) bool {
	return anyMatches(r.patterns, toks) && (len(r.need) == 0 || anyMatches(r.need, toks))
}

func anyMatches(ps []namePattern, toks []string) bool {
	for _, p := range ps {
		if p.matches(toks) {
			return true
		}
	}
	return false
}

func parsePatterns(specs []string) []namePattern {
	out := make([]namePattern, len(specs))
	for i, s := range specs {
		out[i] = parsePattern(s)
	}
	return out
}

// rule builds a nameRule with no need.
func rule(k valueKind, patterns ...string) nameRule {
	return nameRule{kind: k, patterns: parsePatterns(patterns)}
}

// dateRule builds a nameRule that also needs a word that says date or time,
// so "Birth name" is no birth date.
func dateRule(k valueKind, patterns ...string) nameRule {
	return nameRule{kind: k, need: dateWords, patterns: parsePatterns(patterns)}
}

// dateWords are the words that make a name a date's or a time's.
var dateWords = parsePatterns([]string{
	"*date", "datetime", "time", "timestamp", "*datum", "*zeitpunkt", "tijdstip",
})

// semanticText draws a value of kind k: a pick from a small built-in pool
// of English values, or one built from picks, such as a full name from a
// given and a family name. It returns false for kindNone, a date kind and
// any kind it has no draw for. name is the ELEMENT's name; no kind reads it
// yet, and it is there so a caller passes what it classified.
func (s sampler) semanticText(k valueKind, name string) (string, bool) {
	draw, ok := textDraws[k]
	if !ok {
		return "", false
	}
	return draw(s), true
}

// fallbackText is the text RandomFill writes for an ELEMENT named name
// whose kind it does not know: the name and a number from 1 to 9999.
func (s sampler) fallbackText(name string) string {
	return name + " " + strconv.Itoa(1+s.intN(9999))
}

// identifier draws an identifier: "ID-" and six digits, from 000001 to
// 999999. Every DV_IDENTIFIER RandomFill builds draws one, so it is
// written digit by digit, with one allocation.
func (s sampler) identifier() string {
	n := 1 + s.intN(999999)
	b := [9]byte{'I', 'D', '-'}
	for i := len(b) - 1; i >= 3; i-- {
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[:])
}

// semanticDate draws a date of kind k, in whole days from now: a birth
// date 15 to 95 years before it, a death date 1 to 1825 days before it, a
// past date 1 to 730 days before it and a future date 1 to 1095 days after
// it. It returns false for every other kind.
func (s sampler) semanticDate(k valueKind, now time.Time) (time.Time, bool) {
	if k == kindBirthDate {
		earliest, latest := now.AddDate(-95, 0, 0), now.AddDate(-15, 0, 0)
		// Whole days between them, rounded down, so a day of 23 hours
		// where the clock changes keeps the draw inside the window.
		days := int(latest.Sub(earliest) / (24 * time.Hour))
		return earliest.AddDate(0, 0, s.intN(days+1)), true
	}
	w, ok := dayWindows[k]
	if !ok {
		return time.Time{}, false
	}
	return now.AddDate(0, 0, w.first+s.intN(w.last-w.first+1)), true
}

// dateForms writes t, a drawn date of kind k, as a DV_DATE holds it, in
// fewer fields each time: the date, then its year and month, then its
// year, so a C_DATE's pattern takes the first it accepts (firstAccepted).
// Each form lies on the side of now k's date lies on (side), compared with
// now written in the same layout: where it would be now's own day, month
// or year, it is written one day, month or year further from now.
func dateForms(t, now time.Time, k valueKind) []string {
	side := k.side()
	out := make([]string, 0, len(dateLayouts))
	for _, f := range dateLayouts {
		s := t.Format(f.layout)
		if side != 0 && strings.Compare(s, now.Format(f.layout)) != side {
			s = f.move(t, side).Format(f.layout)
		}
		out = append(out, s)
	}
	return out
}

// dateLayouts are the layouts dateForms writes a date in, the full one
// first, each with move, which moves a date n of the layout's periods.
// move starts a month from its first day, so a date late in a month moves
// to the month before or after, not to a day AddDate normalises back into
// the same month.
var dateLayouts = [...]struct {
	layout string
	move   func(t time.Time, n int) time.Time
}{
	{layout: time.DateOnly, move: func(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) }},
	{layout: "2006-01", move: func(t time.Time, n int) time.Time {
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).AddDate(0, n, 0)
	}},
	{layout: "2006", move: func(t time.Time, n int) time.Time { return t.AddDate(n, 0, 0) }},
}

// side is the side of Options.Now a date of kind k lies on: -1 before it
// for a birth, death or past date, 1 after it for a future date, and 0
// for every other kind.
func (k valueKind) side() int {
	switch {
	case k == kindFutureDate:
		return 1
	case k.isDate():
		return -1
	}
	return 0
}

// dateTimeForms writes t, a drawn date of kind k at a clock time, in UTC,
// as a DV_DATE_TIME holds it, in fewer fields each time: RFC 3339 first,
// then with no zone, then to the minute and to the hour, each with Z first
// and then with no zone, and then as dateForms writes its date against now
// in UTC, so a C_DATE_TIME's pattern takes the first it accepts
// (firstAccepted). t lies a day or more from now, so a form with a clock
// time lies on its side of now as it is.
func dateTimeForms(t, now time.Time, k valueKind) []string {
	t = t.UTC()
	date := t.Format(time.DateOnly)
	out := make([]string, 0, 6+len(dateLayouts))
	for _, clock := range [...]string{"15:04:05", "15:04", "15"} {
		at := date + "T" + t.Format(clock)
		out = append(out, at+"Z", at)
	}
	return append(out, dateForms(t, now.UTC(), k)...)
}

// dayWindows are the days from now, first to last, a date of each kind but
// a birth date is drawn among.
var dayWindows = map[valueKind]struct{ first, last int }{
	kindDeathDate:  {first: -1825, last: -1},
	kindPastDate:   {first: -730, last: -1},
	kindFutureDate: {first: 1, last: 1095},
}

// pick draws one entry of pool.
func (s sampler) pick(pool []string) string {
	return pool[s.intN(len(pool))]
}

// pickFrom returns a draw of one entry of pool.
func pickFrom(pool []string) func(sampler) string {
	return func(s sampler) string { return s.pick(pool) }
}

// textDraws draws a value of each text kind. A kind absent here, kindNone
// and the date kinds, has no text.
var textDraws = map[valueKind]func(sampler) string{
	kindGivenName:        pickFrom(givenNames),
	kindFamilyName:       pickFrom(familyNames),
	kindPersonName:       func(s sampler) string { return s.pick(givenNames) + " " + s.pick(familyNames) },
	kindPseudonym:        pickFrom(pseudonyms),
	kindPersonTitle:      pickFrom(personTitles),
	kindNameSuffix:       pickFrom(nameSuffixes),
	kindGroupName:        pickFrom(groupNames),
	kindCareTeamName:     pickFrom(careTeamNames),
	kindOrganisationName: pickFrom(organisationNames),
	kindRoleName:         pickFrom(roleNames),
	kindAddressLine:      func(s sampler) string { return strconv.Itoa(1+s.intN(250)) + " " + s.pick(streets) },
	kindHouseNumber:      func(s sampler) string { return strconv.Itoa(1 + s.intN(250)) },
	kindCity:             pickFrom(cities),
	kindDistrict:         pickFrom(districts),
	kindState:            pickFrom(states),
	kindPostalCode:       func(s sampler) string { return fmt.Sprintf("%05d", 10000+s.intN(90000)) },
	kindCountry:          pickFrom(countries),
	// 07700 900000 to 900999 is a UK range set aside for drama, so it
	// reaches no one.
	kindPhone: func(s sampler) string { return fmt.Sprintf("+44 7700 900%03d", s.intN(1000)) },
	kindEmail: func(s sampler) string {
		return strings.ToLower(s.pick(givenNames)+"."+s.pick(familyNames)) + "@example.org"
	},
	kindURL:             func(s sampler) string { return "https://www.example.org/" + s.pick(urlPaths) },
	kindQualification:   pickFrom(qualifications),
	kindRelationship:    pickFrom(relationships),
	kindIdentifier:      sampler.identifier,
	kindNote:            pickFrom(notes),
	kindSerialNumber:    func(s sampler) string { return fmt.Sprintf("SN-%08d", s.intN(100000000)) },
	kindBatchNumber:     func(s sampler) string { return fmt.Sprintf("LOT-%c%05d", 'A'+rune(s.intN(26)), s.intN(100000)) },
	kindCatalogueNumber: func(s sampler) string { return fmt.Sprintf("CAT-%06d", s.intN(1000000)) },
	kindModel:           pickFrom(models),
	kindVersion: func(s sampler) string {
		return fmt.Sprintf("%d.%d.%d", 1+s.intN(9), s.intN(20), s.intN(50))
	},
	kindManufacturer:   pickFrom(manufacturers),
	kindDeviceName:     pickFrom(deviceNames),
	kindMedication:     pickFrom(medications),
	kindDoseDirection:  pickFrom(doseDirections),
	kindRoute:          pickFrom(routes),
	kindProcedure:      pickFrom(procedures),
	kindDiagnosis:      pickFrom(diagnoses),
	kindSymptom:        pickFrom(symptoms),
	kindLabTest:        pickFrom(labTests),
	kindBodySite:       pickFrom(bodySites),
	kindSpecimen:       pickFrom(specimens),
	kindCausativeAgent: pickFrom(causativeAgents),
	kindManifestation:  pickFrom(manifestations),
	kindVaccine:        pickFrom(vaccines),
	kindClinicalReason: pickFrom(clinicalReasons),
	kindSpecialty:      pickFrom(specialties),
	kindUnit:           pickFrom(units),
}

// exactNameKinds are the kinds of whole normalised names, looked up before
// nameRules: names a rule would read otherwise, such as "Postal code",
// which the rule for "code" would make kindNone, and words too loose to be
// rules, such as "Title".
var exactNameKinds = map[string]valueKind{
	"postal code":          kindPostalCode,
	"post code":            kindPostalCode,
	"zip code":             kindPostalCode,
	"specimen type":        kindSpecimen,
	"sample type":          kindSpecimen,
	"title":                kindPersonTitle,
	"titel":                kindPersonTitle,
	"prefix":               kindPersonTitle,
	"suffix":               kindNameSuffix,
	"state":                kindState,
	"dob":                  kindBirthDate,
	"last updated":         kindPastDate,
	"zuletzt aktualisiert": kindPastDate,
	"laatst bijgewerkt":    kindPastDate,
}

// nameRules are tried in order on a name exactNameKinds does not hold, and
// the first that matches gives its kind. Order decides between rules that
// both match: the words that make a name no value of a kind come first, so
// "Address type" is kindNone; dates come before the words they qualify, so
// "Date of manufacture" is a date and not a manufacturer; a unit before a
// dose, so "Dose unit" is a unit; a role before an organisation, so "Role
// in organisation" is a role.
//
//nolint:misspell // Dutch and German words, spelled as templates write them.
var nameRules = []nameRule{
	rule(kindNone,
		"type", "typ", "kind", "category", "kategorie", "categorie", "*status", "code", "indicator",
		"accuracy", "age", "alter", "leeftijd", "duration", "dauer", "duur", "interval",
		"period", "zeitraum", "number of", "anzahl", "aantal", "count", "certainty",
		"sicherheit", "zekerheid", "severity", "schweregrad", "method", "methode", "mechanism",
		"purpose", "zweck", "use", "flag", "presence", "vorhanden*", "blood group", "blutgruppe"),

	dateRule(kindBirthDate, "birth", "born", "geboorte*", "geburt*", "birthdate"),
	dateRule(kindDeathDate, "death", "died", "deceased", "overlijden*", "overleden", "todes*", "tod",
		"verstorben", "sterbe*"),
	dateRule(kindFutureDate, "expiry", "expiration", "expires", "expire", "verval*", "ablauf*",
		"target", "due", "stop", "end", "ende", "einde", "eind*", "review", "proposed", "next",
		"planned", "scheduled", "required", "latest", "valid to", "gultig bis", "geldig tot", "until"),
	rule(kindPastDate, "onset", "auftreten*", "last updated", "zuletzt aktualisiert", "laatst bijgewerkt"),
	dateRule(kindPastDate, "recognised", "recognized", "feststellung", "vastgesteld", "updated",
		"aktualisiert", "bijgewerkt", "collected", "collection", "entnahme", "afname", "received",
		"eingang", "ontvangen", "analysed", "analyzed", "issued", "issue", "ausgestellt", "uitgifte",
		"created", "creation", "erstellt", "aangemaakt", "manufacture", "manufactured", "herstellung*",
		"productie", "start", "started", "begin", "beginn", "resolution", "genesung", "report",
		"recorded", "performed", "administered", "decision", "valid from", "gultig ab",
		"geldig vanaf", "first", "erste*", "last", "letzte*", "actual"),

	rule(kindNote, "comment", "comments", "kommentar", "opmerking", "opmerkingen", "toelichting",
		"annotation", "annotations", "annotatie", "annotaties", "note", "notes", "notiz", "notizen",
		"bemerkung", "remark", "remarks", "aantekening"),

	rule(kindEmail, "email", "e mail", "emailadres", "e mailadres", "electronic mail", "elektronisch adres"),
	rule(kindURL, "url", "uri", "website", "web address", "webadres", "homepage", "internet adres"),
	rule(kindPhone, "telephone", "phone", "telefon", "telefoon", "telefoonnummer", "telefonnummer",
		"mobile", "mobil", "mobiel", "fax", "pager"),
	rule(kindIdentifier, "identifier", "id", "identification", "identificatie", "identifikation",
		"kennung", "kennzeichen", "nummer", "uid", "udi", "mrn", "bsn", "polisnummer"),
	rule(kindHouseNumber, "house number", "huisnummer", "hausnummer", "street number",
		"building number", "property number", "sub unit"),
	rule(kindPostalCode, "postcode", "postleitzahl", "plz", "zip", "zipcode"),
	rule(kindState, "province", "provincie", "territory", "bundesland", "canton", "kanton"),
	rule(kindDistrict, "district", "county", "kreis", "landkreis", "bezirk", "gemeente", "gemeinde",
		"municipality"),
	rule(kindCity, "city", "town", "stadt", "stad", "woonplaats", "plaats", "ort", "wohnort"),
	rule(kindCountry, "country", "land", "geboorteland", "geburtsland", "herkunftsland",
		"nationality", "nationaliteit", "staatsangehorigkeit"),
	rule(kindAddressLine, "address line", "adres regel", "adresregel", "adresszeile", "street",
		"strasse", "straat", "straatnaam", "address", "adres", "*adres", "adresse", "anschrift"),

	rule(kindGivenName, "given name", "first name", "forename", "voornaam", "voornamen", "vorname",
		"roepnaam", "rufname", "call name", "middle name"),
	rule(kindFamilyName, "family name", "surname", "last name", "achternaam", "nachname",
		"familienname", "geslachtsnaam", "maiden name", "meisjesnaam", "meisjes naam", "birth name",
		"geburtsname", "partnernaam"),
	rule(kindPseudonym, "alias", "nickname", "pseudonym", "pseudoniem", "spitzname", "bijnaam"),
	rule(kindPersonName, "full name", "person name", "person s name", "persons name", "patient name",
		"carer name", "carer", "caregiver", "family member name", "familienmitglied*", "contact name",
		"professional name", "preferred name", "previous name", "registered name", "unstructured name",
		"volledige naam", "voorkeursnaam", "officiele naam", "andere naam", "tijdelijke naam",
		"pasgeboren naam"),
	rule(kindPersonTitle, "honorific", "academic title", "anrede"),
	rule(kindNameSuffix, "name suffix", "suffix"),
	rule(kindCareTeamName, "care team", "team name", "team", "organisational team", "zorgteam",
		"behandelteam"),
	rule(kindGroupName, "group name", "group", "gruppe", "groep"),
	rule(kindRelationship, "relationship", "relation", "relatie", "beziehung", "verwandtschaft*"),
	rule(kindRoleName, "role", "rolle", "rol", "functie", "occupation", "beruf*", "job title"),
	rule(kindOrganisationName, "organisation", "organization", "organisatie", "organisational",
		"business name", "enterprise name", "company", "bedrijf", "firma", "practice", "praxis",
		"praktijk", "hospital", "krankenhaus", "ziekenhuis", "klinik", "kliniek", "clinic",
		"einrichtung", "instelling", "zorgaanbieder", "provider", "facility", "institution"),
	rule(kindQualification, "qualification", "qualifikation", "kwalificatie", "credential", "diploma"),

	rule(kindSerialNumber, "serial", "serial number", "seriennummer", "serienummer"),
	rule(kindBatchNumber, "batch", "lot", "lot number", "charge", "chargennummer", "batchnummer",
		"partijnummer"),
	rule(kindCatalogueNumber, "catalogue", "catalog", "katalog*", "catalogus*"),
	rule(kindModel, "model", "modell", "modelnummer"),
	rule(kindVersion, "version", "versie", "firmware"),
	rule(kindManufacturer, "manufacturer", "hersteller", "fabrikant", "producent", "vendor"),
	rule(kindDeviceName, "device name", "device", "gerat", "gerate*", "hulpmiddel", "instrument"),

	rule(kindVaccine, "immunisation", "immunization", "immunisatie", "vaccine", "vaccin*", "impf*"),
	rule(kindSymptom, "symptom*", "anzeichen*", "klacht*", "symptoom", "sign"),
	rule(kindLabTest, "test", "laboratory test", "laboratory result", "lab test", "laborwert",
		"laboruntersuchung", "laborparameter", "analyte", "bepaling"),
	rule(kindProcedure, "procedure", "procedures", "eingriff", "prozedur", "verrichting", "ingreep",
		"operation", "surgery", "intervention"),
	rule(kindUnit, "unit", "units", "einheit", "eenheid", "dose form", "dosage form",
		"darreichungsform", "toedieningsvorm"),
	rule(kindRoute, "route", "applicatieweg", "toedieningsweg", "verabreichungsweg", "applikationsweg"),
	rule(kindDoseDirection, "dose", "dosage", "dosis", "dosierung", "dosering", "direction",
		"directions"),
	rule(kindMedication, "medication", "medicament", "medicatie", "medikament*", "drug",
		"arzneimittel", "geneesmiddel"),
	rule(kindSpecialty, "specialty", "speciality", "specialism", "specialisme", "fachrichtung",
		"fachgebiet", "fachabteilung", "service", "dienstleistung", "department", "afdeling",
		"abteilung", "discipline"),
	rule(kindBodySite, "body site", "site", "korperstelle", "*korperstelle", "lokalisation",
		"measurement location", "location of measurement", "specific location", "lichaamslocatie",
		"anatomical location"),
	rule(kindSpecimen, "specimen", "probe", "probenart", "probenmaterial", "monster", "sample"),
	rule(kindCausativeAgent, "causative agent", "allergen", "allergeen", "substance", "substanz",
		"stof", "trigger"),
	rule(kindManifestation, "manifestation", "reaction", "reaktion", "reactie"),
	rule(kindClinicalReason, "reason", "indication", "indicatie", "indikation", "grund", "reden",
		"anlass"),
	rule(kindDiagnosis, "problem", "diagnos*", "*diagnose", "probleem", "condition", "aandoening",
		"erkrankung", "krankheit", "disease", "disorder"),
	rule(kindNote, "description", "beschreibung", "omschrijving", "beschrijving", "interpretation",
		"narrative", "summary", "samenvatting", "zusammenfassung"),
}
