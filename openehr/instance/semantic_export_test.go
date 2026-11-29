package instance

import (
	"slices"
	"strings"
)

// PlausibleText reports whether s is a value RandomFill draws for the open
// plain DV_TEXT value of an ELEMENT named name read in context, the party
// class or RM type the generator reads the name in (enterRoot), for the
// kinds the black-box tests read: a note, a
// group name, an organisation name and a person's full name. It is false
// for any other kind.
func PlausibleText(name, context, s string) bool {
	k := classifyName(name, context)
	if k == kindPersonName {
		for _, given := range givenNames {
			if family, ok := strings.CutPrefix(s, given+" "); ok && slices.Contains(familyNames, family) {
				return true
			}
		}
		return false
	}
	return slices.Contains(plausiblePools[k], s)
}

// plausiblePools are the pools PlausibleText reads for the kinds drawn by
// a pick of one entry.
var plausiblePools = map[valueKind][]string{
	kindNote:             notes,
	kindGroupName:        groupNames,
	kindOrganisationName: organisationNames,
}

// IsOrganisationName reports whether s is an organisation name RandomFill
// draws, as it does for a DV_IDENTIFIER's open issuer.
func IsOrganisationName(s string) bool {
	return slices.Contains(organisationNames, s)
}
