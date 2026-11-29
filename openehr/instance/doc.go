// Package instance synthesises an RM object graph from a compiled
// operational template. It is the inverse of openehr/validation:
// where validation walks an OPT and an existing RM tree in lockstep
// emitting issues, this package walks an OPT and constructs the RM
// tree, valuing each primitive leaf from the template's primitive
// constraint the way [Options.ValueFill] says.
//
// The public entry point is [Generate]:
//
//	name := "Test"
//	out, err := instance.Generate(ctx, compiled, instance.Options{
//	    Policy:    instance.Large,
//	    Territory: "NL",
//	    Composer:  &rm.PartyIdentified{Name: &name},
//	})
//
// Typed accessors ([AsComposition], [AsObservation], …) cast the
// returned `any` into a concrete RM root for downstream code that
// knows the template's root type.
//
// # Policies
//
// Under every policy the generator skips an attribute the template
// prohibits (an existence of 0..0), unless an RM rule needs it, such as
// an attribute the BMM marks mandatory, which it then writes as if the
// template allowed it; and it never visits one no serialization
// carries, the BMM functions and RESOURCE_DESCRIPTION.parent_resource
// that rminfo.IsNonStorableAttr names, nor a locatable's uid, which
// the identity rule decides: a locatable gets a uid only where the
// template requires it, so the server that stores a generated object gives
// it its id. Nor does it visit an optional attribute whose item structure,
// an ITEM_TREE, ITEM_LIST or ITEM_TABLE, would hold no item, such as a
// protocol whose tree holds an optional slot alone; one the RM or the
// template requires, such as an event's data, is written with no items.
// Under every policy an RM rule can need
// more than the policy visits, such as an ELEMENT's value or null
// flavour, or a DV_MULTIMEDIA's
// uri where the template prohibits its data or its media type is not a
// text one, which the generator then
// builds as a visit does, from the attribute's first allowed template
// child where it has one; and a visited multi-valued attribute is topped
// up to its lower bound.
//
// The three policies follow the levels of the ITS-REST template
// example's detail_level:
//
//   - Medium: the required attributes, and those with an allowed template
//     child (one whose occurrences upper bound is not 0). An attribute is
//     required when the BMM marks it mandatory, when its existence or
//     cardinality lower bound is at least 1, or when it is a list that
//     holds an allowed template child, not a slot, whose occurrences lower
//     bound is at least 1. Such a child makes no list required where the
//     template prohibits the list, or where the RM types its items as
//     primitive values, such as a DV_MULTIMEDIA's data. A visited
//     multi-valued attribute gets its members as under Large, except that
//     an optional child whose identity a required sibling, or an earlier
//     one that gets a member of its own, carries gets none, unless it
//     holds an archetype, as a root itself or below it, that none of those
//     siblings holds. So Medium builds a member of each optional archetype
//     under an attribute, and of a further use of one only where that use
//     holds another archetype, the medium level. It is the zero value, and
//     so the default.
//   - Required: the required attributes, in the sense above, but not one
//     that only its cardinality lower bound asks for, nor one merely
//     because it has an allowed template child, except a composition's
//     context, which it visits as Medium does, so the context every
//     policy writes is built under the template's constraints, and a
//     composition's content or a section's items that hold an entry: an
//     archetype root of an ENTRY class or GENERIC_ENTRY, or a section
//     whose items hold one. A visited multi-valued attribute gets each
//     allowed child that is not a slot as many times as its occurrences
//     lower bound says, and one member of each optional entry, and of each
//     optional section on the way to one, that Medium builds there; any
//     other optional child gets none. So it builds the data points the
//     template makes mandatory, a composition's context, and each entry
//     the content names with only its mandatory parts, the required
//     level. An RM rule can still add a node, such as the null flavour of
//     an element whose value the template leaves optional, so its tree is
//     not always smaller than Medium's.
//   - Large: every attribute the visit rule allows, the optional ones the
//     template names included. A visited multi-valued attribute gets at
//     least one member of each allowed child that is not a slot, each
//     use of one archetype, named or not, included, and two of a child
//     whose occurrences upper bound is above 1 or unbounded, within the
//     attribute's cardinality. So Large builds a member of every optional
//     archetype the template names, and of every use of one, except one
//     that holds only content the template does not describe (below), and
//     a second member of each that may repeat. It also writes a fixed set
//     of optional RM attributes the template does not name, where the
//     template does not prohibit them: a composition's feeder_audit, whose
//     originating system audit has a system id and the clock as its time;
//     an event context's end_time, from the clock, its
//     health_care_facility, a PARTY_IDENTIFIED named example, and one
//     participation; an entry's provider, a PARTY_SELF, and one other
//     participation; and an activity's timing, an ISO 8601 recurring
//     interval in the formalism ISO8601. Each participation has a
//     performer that is a PARTY_IDENTIFIED named example, the mode openehr
//     193|not specified| and the function text unknown. An attribute the
//     template names is built as the template says, or left out where the
//     template prohibits it. Not
//     written are an entry's workflow_id and guideline_id, a locatable's
//     links, and a history's duration and period. Large is the SDK's
//     complete level: every root it returns meets the template and the RM,
//     apart from the exceptions this documentation names, so it can be
//     committed, where the ITS-REST complete level, every data point the
//     template allows, is reference guidance. The
//     composition builder seeds a Builder with Large short of the second
//     members and of these RM attributes, the nodes its Set routes values
//     into.
//
// Under Large and Medium the generator builds an optional node only where
// it holds more than content the template does not describe: a slot fill;
// a LOCATABLE built from the BMM type of an attribute the template gives
// no allowed child, such as the placeholder element of a list the template
// leaves empty where the RM, or the cardinality of a list the template
// requires by its existence, asks for a member; or a template node of a class that is always an archetype root
// for which the template names no archetype id, such as an ADMIN_ENTRY
// defined inline under a SECTION, since the generator invents no
// archetype id. An optional child gets no member of its own when it is a
// slot or such a node, or when an attribute of its own that is required
// can only be given such members: the attribute has no allowed child and
// its member would be a LOCATABLE, every allowed child of it is a slot or
// such a node, or it is single-valued and the child that builds its member
// is one. An attribute that is not required, in the sense the Medium
// policy above gives, or that only its cardinality lower bound asks for,
// is not visited when every member it would get is such content or such a
// child: a cardinality lower bound counts the members of a list that
// exists, so such a list is left out as Required leaves it out. A list with a child that makes it required
// is visited, so that child gets its members although they hold only such
// content. A composition's context is the exception: every policy writes
// one, so the walk visits it whatever its members need. The check reads a
// node's own attributes only: below a node the template or the RM
// requires, the walk builds what it always builds, placeholders and slot
// fills included where something asks for a member, so the described
// content around them is kept.
//
// Under every policy, a visited multi-valued attribute gets no more
// members than its cardinality upper bound, and within that bound the
// children whose occurrences lower bound is at least 1 get the room for
// their members first: any other child, before or after them, takes only
// the room they leave. An attribute left with fewer members than it needs
// is topped up with members of its first allowed child that needs no
// such content and whose identity no earlier sibling carries, else of its
// first allowed child that is not a slot, else with fills of its first
// slot. Where only the attribute's existence asks for a member, because
// neither the RM, nor its cardinality, nor the occurrences of a child it
// allows does, the top-up takes only the first of these, and the attribute
// is left with no member where it has no such child: a list with no member
// meets its existence. Such a list is still there: an ITEM_TREE's or
// ITEM_LIST's items, or an ITEM_TABLE's rows, the template requires by its
// existence and the walk gives no member is written as an empty list, which
// canonical JSON writes as []. Any other list so left is left out, since
// canonical JSON cannot carry it empty, and the template validator then
// reports it as required. A child's identity is its archetype id when it
// is an archetype root, and its node id otherwise, and a sibling that is a
// slot carries none.
//
// [Minimal] is another name for Required, and [Complete] for Large, the
// SDK's complete level. [ParsePolicy] reads a policy from the names
// required, minimal, medium, large and complete, in any case. Generate
// refuses any other Policy value with [ErrUnsupportedPolicy], before it
// builds anything.
//
// Under every policy, every primitive leaf the walk reaches is valued as
// [Options.ValueFill] says: the constraint's example value under
// [ExampleFill], an in-constraint draw under [RandomFill]. Under
// [ExampleFill] the magnitude of a quantity or a count takes a
// representative value of its range instead: the middle of a range with
// both bounds, rounded to the decimals a draw keeps, a count's to a whole
// number; and otherwise 10, or the range's bound nearest 10 where the range
// does not admit 10. A value on a bound the range excludes moves one step, a unit in
// its last decimal, inside it. So a range from 0 to 1000 gives 500, one
// from 0 up gives 10, and no constraint gives 10; a constraint with a list,
// or one that rejects that value, keeps its own example. A quantity's
// drawn magnitude is rounded to the template's precision, with no decimals
// where the precision admits 0 alone and at most two otherwise. Under a
// quantity constraint, under a real constraint with no list, whether its
// range has bounds or not, or where the template leaves it unconstrained,
// it lies inside its range away from 0 and from the range's bounds, or
// from 1 to 100 where the range is open or there is none; a
// count's drawn magnitude, where its range is open or bounded on one side
// or the template leaves it unconstrained, is drawn the same way as a whole
// number, so it is never 0; a proportion's drawn numerator and denominator
// are rounded the same way; and a duration's drawn value is not zero, a
// count of one designator its constraint accepts, such as P3Y or PT7H,
// from 1 to 12 where the constraint has no range and spread across
// the range where it has one, in a designator the range is written in where
// the constraint accepts it. A duration whose value the template leaves
// unconstrained is drawn under [RandomFill] too, from 1 to 12 of any
// designator, and is P0D under [ExampleFill]. Where the template leaves a text
// open, with no constraint of its own or a string constraint with neither
// a list nor a pattern, both fills write a value that means something.
// Under [ExampleFill] a plain DV_TEXT that is an ELEMENT's value takes the
// name of that ELEMENT, and a DV_IDENTIFIER takes the id ID-0001 and, where
// the template allows an issuer, the issuer Example issuer. Under
// [RandomFill] that DV_TEXT takes a plausible English value the ELEMENT's
// name gives, read in the context of the nearest archetype root around it
// that is a party or whose archetype's concept names a party class, else
// of the nearest archetype root around it, such as a person's name for
// Full name in a PERSON or for Name in a CLUSTER.person, or the name, a space
// and a number from 1 to 9999 where the name gives no kind of value it
// knows; the DV_IDENTIFIER takes ID- and six drawn digits, and a drawn
// organisation name as its issuer; and a DV_DATE or DV_DATE_TIME that is an
// ELEMENT's value, with no constraint or one with no range, whose name gives
// a kind of date takes a date of that kind counted from [Options.Now]: a
// birth date 15 to 95 years before it, a death or past date before it, a
// future date after it. Under both, the DV_TEXT takes example where its
// ELEMENT's name is only an RM type, and any other plain DV_TEXT, such as a
// participation's function, takes example; and a DV_PARSABLE takes
// <example/> for an XML formalism, {} for a JSON one and example for any
// other. A coded text never takes such a value: its text is its code's,
// as below. Where an RM
// rule narrows what the constraint leaves open, the value is taken from
// what is left: a PARTY_REF's type is a party class name, a TERM_MAPPING's
// match one of >, =, < and ?, a magnitude_status one of =, <, >, <=, >=
// and ~, a DV_EHR_URI's value one with the ehr scheme (ehr://example where
// the template lists or builds none and admits it), a percentage accuracy
// more than 0 and at most 100, a precision -1 or more, an ordered value with both a normal range and a normal status
// inside that range where the status is N and outside it where the status
// is any other, wherever the value compares with the range's bounds (a
// count, a quantity in the bounds' units, a proportion of the bounds' type,
// by ratio, an ordinal, by value, and a date, a time or a date-time in the
// order the Reference Model checks give interval bounds, as instants where
// two zones differ, and a value with a zone against one without where they
// lie more than 14 hours apart or the one with a zone lies inside the
// other's period at both readings), and an RM Integer, such as a
// DV_ORDINAL's value, inside its 32 bits, the example of a range bounded on
// one side alone staying on that side. Where nothing is left, Generate returns an error wrapping
// [ErrConstraintUnsatisfiable]. Where the template gives an RM attribute
// no value, the generator writes an RM-valid default, unless the
// template's own constraint on that attribute rejects it. A party the
// template gives only as the abstract PARTY_PROXY, or does not name, is a
// PARTY_SELF, as an entry's subject is, except the composer, which is
// Options.Composer, and a participation's performer, a PARTY_IDENTIFIED
// named example unless the template gives it a name, identifiers or an
// external reference. A coded
// attribute the RM keeps within a group or a code set of the openEHR
// terminology, such as a participation's mode, a text's language or a
// multimedia value's media type, keeps a code the walk wrote that the set
// has; otherwise it takes, without a draw, its default where the template
// admits it, else the first code the template lists that the set has, and
// the walk's code stays where the template lists none. A DV_PROPORTION
// is then settled to the rules of its kind, inside the template's
// constraints on its parts: a unitary proportion over 1, a percent over
// 100, a fraction or an integer fraction over whole numbers with no
// precision or the precision 0, any proportion of precision 0, or whose
// template pins is_integral to true, over whole numbers, and every kind
// over a denominator that is not 0. A fraction, an integer fraction and a
// proportion whose template pins is_integral take the precision 0 wherever
// the template admits it. Where the drawn type cannot meet its rule there,
// another type the template allows is taken, and where none can, the
// value stays as the walk wrote it. A
// coded text whose code is in the openEHR terminology, on an attribute the
// RM ties to a group of that terminology (a COMPOSITION's category, an
// INTERVAL_EVENT's math function, a PARTY_RELATED's relationship, …),
// takes as its text that code's rubric in the group, and on any other
// attribute, such as a locatable's name, the rubric every group that holds
// the code gives it, where they all give the same one. A coded text whose
// code is in any other terminology takes the text its own archetype, the
// nearest enclosing archetype root, gives that code, in
// [Options.Language]: under its code string for a local code, and under
// <terminology id>::<code string>, such as SNOMED-CT::248152002, for a code
// of an external terminology, or, where the archetype defines no term
// under that key, under the bare code string unless it is an at-code.
// Either way the walk's text stays where the template's constraint on the
// text rejects the new one, and where the group has no rubric for the
// code, the groups disagree on it, or its own archetype does not define
// it, even where an enclosing archetype does. A coded name whose text the
// template pins and whose
// codes it lists is the exception: where the pin rejects the term text of
// the code the walk wrote, the name takes the first listed code whose term
// text the pin admits, with that text, and it keeps the walk's code and
// text where the pin admits no listed code's term text. A code whose term
// text the pin admits, such as one [RandomFill] drew, stays. A
// DV_MULTIMEDIA of a text media type, text/plain by default, carries
// inline data, the seven bytes of the text "example" under both value
// fills, with that byte count as its size. One of any other media type
// carries a uri instead, with the size 1024: the uri its template child
// gives, or http://example.com where the template names no child for it.
// Where the template prohibits the uri or requires the data, the value
// carries the inline data, and where it prohibits the data, a uri. The
// size the walk wrote stays where the template's constraint on size
// rejects the generator's. A language, encoding or charset the template
// names with no code, on an entry, a text or an encapsulated value, takes
// Options.Language in ISO_639-1 or UTF-8 in IANA_character-sets, and a
// periodic time specification's value keeps the formalism HL7:PIVL or
// HL7:EIVL the walk wrote, else takes HL7:PIVL, or HL7:EIVL where the
// template rejects HL7:PIVL.
//
// Under either value fill, a data value whose node the template's
// constraints give a default value takes that default in place of the
// value the fill wrote, where the default meets the node's constraints: the
// node's own primitive constraint, an attribute the node requires, one it
// prohibits, and the constraint of the allowed child each attribute value
// matches. It takes the default only where the default also keeps the
// Reference Model rules the generator keeps its own values to: each
// attribute the Reference Model marks mandatory is there, on the default
// and on each value it holds, and the default already meets the rules the
// generator settles its own values by, such as a proportion's kind rules, a
// percentage accuracy, a normal range and the code set of a coded attribute
// like a text's language. A default that does not meet its node's
// constraints, or breaks such a rule, leaves the fill's value. An assumed
// value the template states on a primitive constraint is not read.
//
// # Trust model
//
// The OPT walk is authoritative. RM children are created from the
// openehr/rm/typereg registry (typereg.Default.Lookup), directly or
// through [internal/templateinstance/rmwrite.NewRM], attached via
// rmwrite EnsureSingle / AppendMultiple, and decorated
// with LOCATABLE bookkeeping (archetype_node_id, name, uid,
// archetype_details) here in the instance package. rmwrite stays
// focused on the attribute setter contract, the inverse of the
// generated attribute access the validators read through.
//
// # Dependencies
//
// The exported Generate signature takes the public compiled template
// openehr/templatecompile.Compiled; this package also imports
// openehr/rm, openehr/rm/typereg, openehr/rm/rminfo, openehr/template,
// openehr/template/constraints, openehr/terminology,
// internal/templatecompile (engine node types),
// internal/templateinstance/rmwrite, internal/templateinstance/builderseed
// (the composition builder's mark), internal/bmmtype and
// internal/rmroots. It does not import openehr/serialize,
// openehr/client, transport, auth, openehr/composition (which uses
// this package, not the reverse), or openehr/validation.
package instance
