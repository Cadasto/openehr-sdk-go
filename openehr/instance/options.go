package instance

import (
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"strings"
	"time"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
)

// Policy controls which attributes the generator visits. Under every
// policy it skips an attribute the OPT prohibits (an existence of 0..0),
// unless an RM rule needs it, such as an attribute the BMM marks
// mandatory, and never visits one no serialization carries, the BMM
// functions and RESOURCE_DESCRIPTION.parent_resource that
// rminfo.IsNonStorableAttr names, or a locatable's uid, which the
// identity rule decides. Nor does it visit an optional attribute whose
// item structure would hold no item, such as a protocol whose ITEM_TREE
// holds an optional slot alone. Under every policy an RM rule can need more
// than the policy visits, such as an ELEMENT's value or null_flavour,
// and a visited
// multi-valued attribute is topped up to its lower bound. [ValueFill],
// not the policy, decides how a primitive leaf is valued. Medium,
// Required and Large are the only levels, and Medium, the zero value, is
// the default; Minimal and Complete are other names for Required and
// Large. [Generate] refuses any other value with [ErrUnsupportedPolicy].
// [ParsePolicy] reads a policy from its name.
type Policy int

const (
	// Medium builds a member of each optional archetype under an
	// attribute, and of a further use of one only where that use holds
	// another archetype, what the ITS-REST template example calls
	// detail_level=medium. It visits the required
	// attributes, and those with an allowed OPT child: an attribute the
	// BMM marks mandatory, one whose existence or cardinality lower bound
	// is bounded and at least 1, and one with an OPT child whose
	// occurrences upper bound is not 0. A visited multi-valued attribute
	// gets its members as under Large, except that an optional child
	// whose identity a required sibling, or an earlier optional one that
	// gets a member of its own, carries gets none of its own, unless it
	// holds an archetype, as a root itself or below it, that none of those
	// siblings holds. A child's identity is its archetype id when it is an
	// archetype root, and its node id otherwise. Medium is the zero value,
	// so Options with no Policy builds it.
	Medium Policy = iota
	// Required builds the data points the template makes mandatory, a
	// composition's context and a member of each entry the content names,
	// what the ITS-REST template example calls detail_level=required. It
	// visits the required attributes: an attribute the BMM marks
	// mandatory, one whose existence lower bound is bounded and at least
	// 1, or a multi-valued one holding an allowed OPT child that is not a
	// slot and whose occurrences lower bound is at least 1. A cardinality
	// lower bound alone does not make it visit an attribute, and nor does
	// an allowed OPT child, with two exceptions:
	//   - a COMPOSITION's context, which it visits as Medium does, so the
	//     context every policy writes is built under the OPT's constraints;
	//   - a COMPOSITION's content and a SECTION's items that hold an
	//     entry, an archetype root of an ENTRY class or GENERIC_ENTRY, or
	//     a SECTION whose items hold one.
	//
	// A visited multi-valued attribute gets occurrences.lower members of
	// each allowed OPT child that is not a slot, and one member of each
	// optional entry, and of each optional SECTION on the way to one, that
	// Medium builds there; any other optional child gets none of its own.
	// So each entry holds only its mandatory parts. The top-up to the
	// attribute's lower bound and the RM rules, such as an ELEMENT's value
	// or null_flavour, still apply. An RM rule can add a node, such as the
	// null_flavour of an ELEMENT whose value the template leaves optional,
	// so its tree is not always smaller than Medium's.
	Required
	// Large builds a member of every optional archetype the template
	// names, and of every use of one, that holds more than content the
	// template does not describe (see the package documentation), and
	// two members of each node that may occur more than once. It visits
	// every attribute the visit rule allows: every attribute the compiled
	// node carries, the optional ones the OPT names included. A visited
	// multi-valued attribute gets max(occurrences.lower, 1) members of
	// each allowed OPT child that is not a slot, and
	// max(occurrences.lower, 2) of one whose occurrences upper bound is
	// above 1 or unbounded, within the attribute's cardinality, except an
	// optional child that holds only such content: optional archetype
	// roots each get theirs, of one archetype or of several, whether the
	// template tells them apart by a name or not, and so do optional
	// siblings of one node id. Large also writes a fixed set of optional
	// RM attributes where the template does not name them: a
	// COMPOSITION's feeder_audit, an EVENT_CONTEXT's end_time,
	// health_care_facility and one participation, an ENTRY's provider and
	// one other participation, and an ACTIVITY's timing. It is the SDK's
	// complete level: unlike the ITS-REST template example's
	// detail_level=complete, every data point the template allows, as
	// reference guidance, every root it returns meets the template and the
	// RM, apart from the exceptions the package documentation names, such
	// as a coded attribute whose template admits no code of the set the
	// RM keeps it in, so it can be committed. The composition builder
	// seeds a Builder with Large short of the second members and those RM
	// attributes.
	Large

	// Minimal is another name for Required.
	Minimal = Required
	// Complete is another name for Large, the SDK's complete level.
	Complete = Large
)

// String returns "medium" / "required" / "large" / "unknown" for
// diagnostics. Minimal and Complete print the name of the level they
// stand for.
func (p Policy) String() string {
	switch p {
	case Medium:
		return "medium"
	case Required:
		return "required"
	case Large:
		return "large"
	}
	return "unknown"
}

// ParsePolicy returns the Policy that name names: "required", "minimal",
// "medium", "large" or "complete", in any mix of upper and lower case.
// "minimal" gives Required and "complete" gives Large. Any other text,
// the empty string and a name with a space around it included, returns
// an error wrapping [ErrUnsupportedPolicy] that quotes the text.
func ParsePolicy(name string) (Policy, error) {
	for _, n := range policyNames {
		if strings.EqualFold(name, n.name) {
			return n.policy, nil
		}
	}
	return 0, fmt.Errorf("%w %q", ErrUnsupportedPolicy, name)
}

// policyNames are the names ParsePolicy reads, with the policy each names.
var policyNames = [...]struct {
	name   string
	policy Policy
}{
	{name: "required", policy: Required},
	{name: "minimal", policy: Minimal},
	{name: "medium", policy: Medium},
	{name: "large", policy: Large},
	{name: "complete", policy: Complete},
}

// ValueFill controls how primitive leaves are valued, orthogonally to
// [Policy] (which controls which nodes are materialised). Under either
// fill, a value the template's constraints give a default value of its own
// takes that default where it meets the node's constraints.
type ValueFill int

const (
	// ExampleFill is the default: each primitive leaf gets a single
	// representative value that is byte-identical across calls for one
	// OPT, its PrimitiveConstraint.ExampleValue, but for the magnitude of
	// a quantity or a count, which takes a representative value of its
	// range, as the package documentation describes.
	ExampleFill ValueFill = iota
	// RandomFill draws each leaf from within its constraint (in-range
	// magnitudes, value-set-member codes, enumeration entries), valid by
	// construction and varying between calls, and gives an open text,
	// date or identifier a plausible value read from its ELEMENT's name,
	// as the package documentation describes. Use [Options.ValueSource]
	// to make a run reproducible.
	RandomFill
)

// Any ValueFill other than RandomFill behaves as ExampleFill (the
// RandomFill check in Generate is exact), so an out-of-range value
// degrades to the deterministic example fill rather than erroring.

// String returns "example" / "random" / "unknown" for diagnostics.
func (f ValueFill) String() string {
	switch f {
	case ExampleFill:
		return "example"
	case RandomFill:
		return "random"
	}
	return "unknown"
}

// Options configures one [Generate] invocation. Zero value is valid
// for non-COMPOSITION roots: the Medium policy, the compiled template's
// own language (English when it names none), time.Now().UTC() clock.
type Options struct {
	// Policy is Medium, Required or Large, or Minimal or Complete, their
	// other names. The zero value is Medium. Generate refuses any other
	// value with ErrUnsupportedPolicy.
	Policy Policy

	// Language is the ISO 639-1 code of the COMPOSITION's and every
	// ENTRY's language default. A locatable's name, a coded text's text
	// and an ordinal's symbol take the template's term in this language,
	// or in the template's own language where the template has none in
	// this one; a name the template pins stays as pinned. Empty is read
	// as the compiled template's Language(), then as "en".
	Language string

	// Territory is the ISO 3166-1 alpha-2 code of a COMPOSITION's
	// territory default, required for a COMPOSITION root: empty there
	// returns ErrTerritoryRequired. Any other root ignores it.
	Territory string

	// Composer is the COMPOSITION's composer, required for a COMPOSITION
	// root: nil there, or a nil pointer such as a nil *rm.PartyIdentified,
	// returns ErrComposerRequired. It is written as given, whatever the OPT
	// constrains on composer. Any other root ignores it.
	Composer rm.PartyProxy

	// Now is the clock for unconstrained date-times: every DV_DATE_TIME
	// whose OPT node carries no primitive constraint and gets no OPT
	// value, such as HISTORY.origin, EVENT.time, ACTION.time and
	// EVENT_CONTEXT.start_time. Under RandomFill a date or date-time that
	// is an ELEMENT's value and whose ELEMENT's name gives a kind of date,
	// such as Date of birth, is drawn in whole days from Now instead, at
	// Now's clock time. Zero is read as the current time. Generate
	// writes every date-time it takes from Now in UTC, whatever zone Now
	// carries; tests pin it for determinism.
	Now time.Time

	// UIDSource supplies the uids the generator writes: the uid of every
	// locatable whose OPT requires its uid, and the id value of every
	// object reference it writes that carries none, a ROLE's performer and
	// a PARTY_RELATIONSHIP's source and target among them. The id takes
	// the uid's value in the form of its class: the value itself for a
	// HIER_OBJECT_ID, a GENERIC_ID, a TEMPLATE_ID and a TERMINOLOGY_ID, and
	// the value followed by "::example::1" for an OBJECT_VERSION_ID. An
	// ARCHETYPE_ID takes a fixed id and draws no uid. Any other locatable,
	// a COMPOSITION, an ENTRY, a GENERIC_ENTRY, a PARTY and a
	// PARTY_RELATIONSHIP included, gets no uid, so the server that stores
	// the object gives it its id; a PARTY then breaks the RM rule that it
	// carry one until the server does. Nil falls back to a random RFC 9562 v4 UUID
	// (stdlib uuid.NewV4). [UIDsFrom] gives version-4 uids drawn from a
	// math/rand/v2.Source, so a seeded run is reproducible; tests also pin
	// a counter for deterministic uids. A source that returns nil leaves
	// unset what the generator drew it for: the locatable has no uid, and
	// the reference no id, or an id with an empty value.
	UIDSource func() *rm.HierObjectID

	// ValueFill selects how primitive leaves are valued. Zero value =
	// ExampleFill (the constraint's representative example value).
	// RandomFill draws in-constraint values that vary between calls.
	ValueFill ValueFill

	// ValueSource seeds the in-constraint sampler used when ValueFill is
	// RandomFill; ignored otherwise. A fixed source (e.g.
	// rand.NewPCG(seed, seed)) makes the leaf values byte-reproducible;
	// nil, or a source that holds a nil pointer such as a nil *rand.PCG,
	// draws from the package-global, auto-seeded generator so successive
	// calls differ. The generator never draws a uid from it:
	// the uids come from UIDSource, or from its random fallback.
	//
	// A math/rand/v2.Source is not safe for concurrent use: do not share
	// one Source across concurrent Generate calls. Give each goroutine its
	// own source (or leave it nil to use the concurrency-safe global).
	ValueSource mrand.Source
}

// ErrTerritoryRequired signals that a COMPOSITION-root template
// invocation omitted the Territory option.
var ErrTerritoryRequired = errors.New("instance.Generate: Territory is required for COMPOSITION roots")

// ErrComposerRequired signals that a COMPOSITION-root template
// invocation omitted the Composer option.
var ErrComposerRequired = errors.New("instance.Generate: Composer is required for COMPOSITION roots")

// ErrUnsupportedPolicy signals a policy the package does not define.
// Generate returns it, naming the value, for a Policy option that is none
// of Medium, Required and Large, before it builds anything, and
// ParsePolicy returns it, quoting the text, for a name it does not read.
var ErrUnsupportedPolicy = errors.New("instance: unsupported policy")

// ErrTypeMismatch is returned by AsComposition / AsObservation /
// etc. when the produced root is not the requested concrete type.
var ErrTypeMismatch = errors.New("instance: root type does not match requested accessor")

// ErrNilCompiled signals a nil compiled-template argument.
var ErrNilCompiled = errors.New("instance.Generate: nil compiled template")

// ErrSlotFillUnsupported signals that a required ARCHETYPE_SLOT fill
// could not be synthesized safely from the parsed slot assertions.
var ErrSlotFillUnsupported = errors.New("instance.Generate: required slot fill cannot be synthesized")

// ErrConstraintUnsatisfiable signals that no value the generator can
// derive satisfies what the template asks for: a primitive leaf's
// constraint, for example a C_STRING whose pattern and list admit no
// string; a list the walk visits whose children's occurrences lower bounds
// add up past its cardinality upper bound, so that no instance holds every
// member they ask for (ADL 1.4 VCOC, AOM 2 VACMCO); an attribute the template requires
// that the generator has no writer for, such as a LOCATABLE's feeder_audit
// or links, other than a list that only its existence or its cardinality
// asks a member of; or a bound of a DV_INTERVAL over an abstract ordered
// class that the interval the generator builds cannot hold, such as a
// DV_DATE_TIME upper bound after a DV_DATE lower bound of a
// DV_INTERVAL<DV_TEMPORAL>. The error names the RM type, the attribute and the OPT path,
// and Generate returns no root. It is never wrapped together with
// [ErrSlotFillUnsupported], which concerns slots only, nor with
// [ErrArchetypeIDMissing], which concerns archetype roots only.
var ErrConstraintUnsatisfiable = errors.New("instance.Generate: no value satisfies the template's constraint")

// ErrArchetypeIDMissing signals that the template asks for an object of an
// RM class that is always an archetype root (an ENTRY, a COMPOSITION, a
// PARTY, EHR_STATUS or EHR_ACCESS) but names no archetype for it. Such an
// object could not carry valid archetype_details, so the RM floor would
// reject it, and the generator does not invent an archetype id to avoid
// that. A slot is not such an object: the slot-fill rule stamps it with an
// archetype id, or refuses it with [ErrSlotFillUnsupported]. An archetype
// id the template carries under an xsi:type the operational template reader
// does not recognise is left out in the reader's default mode, so this error
// covers that case too. Such
// a template node is content the template does not describe, so the walk
// meets it only where the template or the RM requires it: under Large and
// Medium an optional one gets no member and an optional attribute whose
// members would all need one is left out. The error names the RM type and
// the OPT path, and Generate returns no root.
// It wraps neither [ErrSlotFillUnsupported] nor
// [ErrConstraintUnsatisfiable], and ErrConstraintUnsatisfiable never wraps
// it.
var ErrArchetypeIDMissing = errors.New("instance.Generate: the template names no archetype for an archetype root")
