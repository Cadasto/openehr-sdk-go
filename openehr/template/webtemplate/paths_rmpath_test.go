package webtemplate_test

// REQ-121 / REQ-053 — every Web Template node's aqlPath resolves through
// rmpath.
//
// The FLAT encoder walks the Web Template and reads each node's value through
// rmpath, and it reads "path not found" as an absent optional. So a node whose
// path rmpath cannot navigate is data the encoder drops without a word: the
// ACTION `ism_transition` it once dropped is the instance that motivated this
// guard. TestInContextLeavesResolveViaRmpath covers the leaves the builder
// synthesises from the RM; this guard covers every node, archetyped or not,
// that the builder emits for any vendored OPT.
//
// For each node it builds an RM instance along the node's own path, one object
// per segment, and asserts rmpath.ItemsAtPath finds something at the path.
// Building the instance uses reflection, which is a test's freedom: rmpath
// itself stays reflection-free (REQ-121).

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	impl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/rminfo"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/rmpath"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// ctxOwnedPaths are the Web Template paths rmpath deliberately leaves
// unresolved, each with its reason. They are the composition metadata the ctx/
// short forms carry on encode (ADR 0015 makes encode ctx/-only), so resolving
// them would spell one value under two keys. The exemption is by path, not by
// template: an entry no vendored template reaches is reported as stale.
var ctxOwnedPaths = map[string]string{
	"/language":           "COMPOSITION.language is carried by ctx/language on encode",
	"/territory":          "COMPOSITION.territory is carried by ctx/territory on encode",
	"/context/start_time": "EVENT_CONTEXT.start_time is carried by ctx/time on encode",
	"/context/setting":    "EVENT_CONTEXT.setting is carried by ctx/setting|code + |value on encode",
}

// derivedAttributes are RM attributes a template may constrain but an instance
// does not store, keyed OWNER.attr, each with its reason. There is nothing at
// such a node for rmpath to resolve, and so nothing the encoder can lose there.
var derivedAttributes = map[string]string{
	"POINT_EVENT.offset": "EVENT.offset is an RM function (time minus HISTORY.origin), not a stored " +
		"attribute: the value lives in the event's time and the history's origin",
}

// errDerived reports a path that reaches one of the derivedAttributes.
type errDerived struct{ key string }

func (e errDerived) Error() string { return e.key + " is derived, not stored" }

// encodedRoot is the one root class the FLAT encoder reaches: MarshalFlat
// takes a *rm.Composition. A Web Template rooted anywhere else (a demographic
// PERSON or ADDRESS) is outside the encoder's reach, so its paths cannot be a
// silent encode loss, and the guard skips it by name.
const encodedRoot = "COMPOSITION"

// nonCompositionRoots are the vendored OPTs the guard skips because their
// Web Template is not rooted at a COMPOSITION, each with the root class it is
// expected to have. A template rooted anywhere else, or an entry whose OPT is
// now rooted at a COMPOSITION, fails the guard instead of passing as a skip.
var nonCompositionRoots = map[string]string{
	"Address.v2.opt":    "ADDRESS",
	"TestPerson.v2.opt": "PERSON",
	// The reference templates of testkit/corpus/reference.
	"openEHR-EHR-EHR_STATUS.t_ehr_status.v1.0.0.opt":             "EHR_STATUS",
	"openEHR-EHR-FOLDER.t_folder.v1.0.0.opt":                     "FOLDER",
	"openEHR-DEMOGRAPHIC-AGENT.t_agent.v1.0.0.opt":               "AGENT",
	"openEHR-DEMOGRAPHIC-GROUP.t_care_team.v1.0.0.opt":           "GROUP",
	"openEHR-DEMOGRAPHIC-GROUP.t_group.v1.0.1.opt":               "GROUP",
	"openEHR-DEMOGRAPHIC-ORGANISATION.t_organisation.v2.0.0.opt": "ORGANISATION",
	"openEHR-DEMOGRAPHIC-PERSON.t_care_provider.v2.0.0.opt":      "PERSON",
	"openEHR-DEMOGRAPHIC-PERSON.t_patient.v2.0.0.opt":            "PERSON",
	"openEHR-DEMOGRAPHIC-ROLE.t_role.v1.0.0.opt":                 "ROLE",
}

// refusedOPTs are the vendored OPTs a build step refuses, each with the step
// that is expected to refuse it. The two skip sets come from different
// branches of the guard and are pinned apart, so a template that starts to
// fail to parse cannot hide as an expected non-COMPOSITION skip, and a new
// refusal in any step fails the guard rather than skipping.
var refusedOPTs = map[string]string{}

// The build steps buildVendored runs, in order.
const (
	stageParser   = "parser"
	stageCompiler = "compiler"
	stageBuilder  = "builder"
)

// refusal is the build step that refused an OPT, and its error.
type refusal struct {
	stage string
	err   error
}

// vendoredOPTs lists every OPT this repository vendors: the template corpus,
// the reference templates vendored from openehr-reference-content and the
// PROBE-086 FLAT conformance template.
func vendoredOPTs(t *testing.T) []string {
	t.Helper()
	corpus, err := filepath.Glob("../../../testkit/corpus/templates/*.opt")
	if err != nil {
		t.Fatal(err)
	}
	reference, err := filepath.Glob("../../../testkit/corpus/reference/templates/*.opt")
	if err != nil {
		t.Fatal(err)
	}
	flat, err := filepath.Glob("../../../testkit/corpus/flat-conformance/templates/*.opt")
	if err != nil {
		t.Fatal(err)
	}
	all := slices.Concat(corpus, reference, flat)
	if len(all) == 0 {
		t.Fatal("no vendored OPT found — corpus layout changed?")
	}
	slices.Sort(all)
	return all
}

// TestWebTemplatePathsResolveViaRmpath — REQ-121, REQ-053. For every node of
// the Web Template built from every vendored OPT rooted at a COMPOSITION,
// rmpath resolves the node's aqlPath on an instance built along it, unless the
// path is ctx/-owned or reaches a derived attribute.
//
// Only the OPTs named in nonCompositionRoots and refusedOPTs may be skipped,
// each for its own recorded reason. The stale-entry checks at the end look
// across all templates, so they run only when every subtest ran: a run
// filtered to one OPT (-run '.../name.opt') leaves them out.
func TestWebTemplatePathsResolveViaRmpath(t *testing.T) {
	exempted := map[string]bool{}
	seen := map[string]bool{}
	ran := 0
	opts := vendoredOPTs(t)
	for _, path := range opts {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			ran++
			seen[name] = true
			c, w, refused := buildVendored(path)
			root := ""
			if w != nil {
				root = w.Tree.RMType
			}
			switch out := classifyOPT(name, refused, root, refusedOPTs, nonCompositionRoots); out.verdict {
			case verdictSkip:
				t.Skip(out.reason)
			case verdictFail:
				t.Fatal(out.reason)
			case verdictCheck:
			}
			var nodes []*webtemplate.Node
			collectNodes(w.Tree, &nodes)
			for _, n := range nodes {
				p := barePath(n.AQLPath)
				if _, owned := ctxOwnedPaths[p]; owned {
					exempted[p] = true
					continue
				}
				root, err := instanceAlong(c, w.Tree.RMType, n, n.AQLPath)
				if derived, ok := errors.AsType[errDerived](err); ok {
					exempted[derived.key] = true
					continue
				}
				if err != nil {
					t.Errorf("%s (%s): cannot build an instance along the path: %v", n.AQLPath, n.RMType, err)
					continue
				}
				items, err := rmpath.ItemsAtPath(root, p)
				if err != nil {
					t.Errorf("%s (%s): rmpath: %v", n.AQLPath, n.RMType, err)
					continue
				}
				if len(items) == 0 {
					t.Errorf("%s (%s): rmpath resolves nothing on an instance built along the path — "+
						"the FLAT encoder would drop a value here without an error. Add the attribute to "+
						"rmpath's childrenAt (%s), or, if it must stay unresolved, exempt it here with the reason",
						n.AQLPath, n.RMType, unresolvedStep(root, p))
				}
			}
		})
	}
	if ran < len(opts) {
		t.Logf("stale-entry checks skipped: %d of %d vendored OPTs ran", ran, len(opts))
		return
	}
	for name := range nonCompositionRoots {
		if !seen[name] {
			t.Errorf("stale nonCompositionRoots entry %q: no such vendored OPT", name)
		}
	}
	for name := range refusedOPTs {
		if !seen[name] {
			t.Errorf("stale refusedOPTs entry %q: no such vendored OPT", name)
		}
	}
	for p, why := range ctxOwnedPaths {
		if !exempted[p] {
			t.Errorf("stale ctxOwnedPaths entry %q (%s): no vendored Web Template has a node there", p, why)
		}
	}
	for k, why := range derivedAttributes {
		if !exempted[k] {
			t.Errorf("stale derivedAttributes entry %q (%s): no vendored Web Template reaches it", k, why)
		}
	}
}

// optVerdict is what the guard does with one vendored OPT.
type optVerdict int

const (
	// verdictCheck: walk the Web Template's nodes.
	verdictCheck optVerdict = iota
	// verdictSkip: an expected skip, recorded in refusedOPTs or nonCompositionRoots.
	verdictSkip
	// verdictFail: neither walked nor an expected skip.
	verdictFail
)

// optOutcome is a verdict with the sentence the test reports for it.
type optOutcome struct {
	verdict optVerdict
	reason  string
}

// classifyOPT decides what the guard does with one OPT, from the refusal its
// build met (nil when it built) and the root class of its Web Template (empty
// when the build was refused, or the template names none). refused and
// nonComposition are the two skip sets, passed in so the decision is a pure
// function that a test can drive with synthetic data:
//
//   - a refusal at the recorded step is a skip, a refusal at any other step or
//     of an OPT with no record is a failure, and an OPT recorded as refused
//     that now builds is a failure;
//   - a root class the OPT is recorded with is a skip, any other root that is
//     not the COMPOSITION (an empty root included) is a failure, and a
//     recorded OPT that is now rooted at a COMPOSITION is a failure.
func classifyOPT(name string, met *refusal, root string, refused, nonComposition map[string]string) optOutcome {
	wantStage, expectRefused := refused[name]
	switch {
	case met != nil && expectRefused && met.stage == wantStage:
		return optOutcome{verdictSkip, fmt.Sprintf("the %s refuses %s, as refusedOPTs records: %v", met.stage, name, met.err)}
	case met != nil:
		return optOutcome{verdictFail, fmt.Sprintf("the %s refuses %s: %v (refusedOPTs expects %s)", met.stage, name, met.err,
			cmp.Or(wantStage, "no refusal at all"))}
	case expectRefused:
		return optOutcome{verdictFail, fmt.Sprintf("%s builds now, but refusedOPTs expects the %s to refuse it: drop the entry", name, wantStage)}
	}
	wantRoot, expectOtherRoot := nonComposition[name]
	switch {
	case expectOtherRoot && root != encodedRoot && root == wantRoot:
		return optOutcome{verdictSkip, fmt.Sprintf("rooted at %s: the FLAT encoder takes a COMPOSITION, so these paths never reach it "+
			"(rmpath does not navigate the demographic classes at all)", root)}
	case root != encodedRoot:
		return optOutcome{verdictFail, fmt.Sprintf("%s is rooted at %q, but nonCompositionRoots expects %s: pin the root or fix the template",
			name, root, cmp.Or(wantRoot, encodedRoot))}
	case expectOtherRoot:
		return optOutcome{verdictFail, fmt.Sprintf("%s is rooted at %s now, but nonCompositionRoots expects %s: drop the entry",
			name, encodedRoot, wantRoot)}
	}
	return optOutcome{verdictCheck, ""}
}

// TestCompiledChildFollowsTheNamePredicate — REQ-121, REQ-053. Walking a Web
// Template node's aqlPath, compiledChild reaches, at every segment whose
// predicate pins a template-level name, the compiled sibling of that id and
// that name, not the first sibling of the id: the guard above builds its
// instance under that sibling, and under another one whose items differ it
// would fail. The Web Template oracles reuse one archetype under several
// names, which the guard's own OPTs do not.
func TestCompiledChildFollowsTheNamePredicate(t *testing.T) {
	webtemplates, err := filepath.Glob(referenceDir + "/*.opt")
	if err != nil {
		t.Fatal(err)
	}
	shared := 0
	for _, path := range append(vendoredOPTs(t), webtemplates...) {
		c, w, refused := buildVendored(path)
		if refused != nil || w.Tree.RMType != encodedRoot {
			continue
		}
		var nodes []*webtemplate.Node
		collectNodes(w.Tree, &nodes)
		for _, n := range nodes {
			segs := splitPath(n.AQLPath)
			cn := c.Root()
			for i, s := range segs {
				cn = compiledChild(cn, s, i == len(segs)-1, n.RMType)
				if s.whole == s.pred {
					continue
				}
				// A named segment is a node the template constrains, so the
				// walk reaches it.
				if cn == nil {
					t.Errorf("%s: %s: no compiled node at the named segment %q", filepath.Base(path), n.AQLPath, s.raw)
					break
				}
				if got := impl.NamePredicate(s.pred, cn.NodeName()); got != s.whole {
					t.Errorf("%s: %s: segment %q reaches the compiled node [%s]", filepath.Base(path), n.AQLPath, s.raw, got)
					break
				}
				if siblings := cn.Parent().Attribute(s.attr).Children(); slices.ContainsFunc(siblings, func(k *templatecompile.CompiledNode) bool {
					return k != cn && k.NodeID() == cn.NodeID() && k.ArchetypeID() == cn.ArchetypeID()
				}) {
					shared++
				}
			}
		}
	}
	// A walk that never meets a named node sharing its id with a sibling would
	// not show that the name chooses between them.
	if shared == 0 {
		t.Fatal("no named segment reaches a node that shares its id with a sibling: the OPTs no longer exercise the name")
	}
	t.Logf("%d named segments reach a node that shares its id with a sibling", shared)
}

// TestSplitPathKeepsQuotedNames — REQ-121. A template-level name may hold a
// slash, a bracket or an escaped quote, and splitPath keeps it inside its
// segment: a bracket in a name would otherwise end or open the predicate.
func TestSplitPathKeepsQuotedNames(t *testing.T) {
	cases := []struct {
		path  string
		whole string // the predicate of the first segment
	}{
		{path: "/items[at0001,'a/b']/value", whole: "at0001,'a/b'"},
		{path: "/items[at0001,'a]b']/value", whole: "at0001,'a]b'"},
		{path: "/items[at0001,'a[b']/value", whole: "at0001,'a[b'"},
		{path: `/items[at0001,'it\'s]']/value`, whole: `at0001,'it\'s]'`},
	}
	for _, tc := range cases {
		segs := splitPath(tc.path)
		if len(segs) != 2 || segs[0].attr != "items" || segs[0].pred != "at0001" || segs[0].whole != tc.whole || segs[1].raw != "value" {
			t.Errorf("splitPath(%q) = %+v, want items[%s] then value", tc.path, segs, tc.whole)
		}
	}
}

// TestClassifyOPT drives every arm of the guard's per-OPT decision with
// synthetic inputs, because today's vendored data reaches only three of them:
// removing any other arm would leave TestWebTemplatePathsResolveViaRmpath green.
func TestClassifyOPT(t *testing.T) {
	refused := map[string]string{"parser-refused.opt": stageParser}
	nonComposition := map[string]string{"address.opt": "ADDRESS"}
	boom := errors.New("boom")
	cases := []struct {
		name    string
		opt     string
		refusal *refusal
		root    string
		want    optVerdict
		// reasonHas is a phrase the reason must carry, so a verdict reached
		// through the wrong arm is caught.
		reasonHas string
	}{
		{"expected refusal at the recorded step", "parser-refused.opt", &refusal{stageParser, boom}, "", verdictSkip, "as refusedOPTs records"},
		{"new refusal at the wrong step", "parser-refused.opt", &refusal{stageBuilder, boom}, "", verdictFail, "refusedOPTs expects parser"},
		{"refusal of an OPT with no record", "plain.opt", &refusal{stageCompiler, boom}, "", verdictFail, "no refusal at all"},
		{"a refused OPT that now builds", "parser-refused.opt", nil, encodedRoot, verdictFail, "drop the entry"},
		{"expected non-COMPOSITION root", "address.opt", nil, "ADDRESS", verdictSkip, "FLAT encoder takes a COMPOSITION"},
		{"root differs from the recorded one", "address.opt", nil, "PERSON", verdictFail, "expects ADDRESS"},
		{"empty root of an OPT with no record", "plain.opt", nil, "", verdictFail, "pin the root"},
		{"empty root of a recorded OPT", "address.opt", nil, "", verdictFail, "expects ADDRESS"},
		{"other root of an OPT with no record", "plain.opt", nil, "PERSON", verdictFail, "pin the root"},
		{"a recorded OPT now rooted at a COMPOSITION", "address.opt", nil, encodedRoot, verdictFail, "drop the entry"},
		{"an ordinary COMPOSITION", "plain.opt", nil, encodedRoot, verdictCheck, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyOPT(tc.opt, tc.refusal, tc.root, refused, nonComposition)
			if got.verdict != tc.want {
				t.Errorf("classifyOPT(%q, %v, %q) = verdict %d (%s), want %d", tc.opt, tc.refusal, tc.root, got.verdict, got.reason, tc.want)
			}
			if !strings.Contains(got.reason, tc.reasonHas) {
				t.Errorf("classifyOPT(%q, %v, %q) reason %q lacks %q", tc.opt, tc.refusal, tc.root, got.reason, tc.reasonHas)
			}
		})
	}
}

// buildVendored reads, compiles and builds one OPT. A non-nil refusal names
// the step that refused it and why, so the caller can tell an expected refusal
// (refusedOPTs) from a new one.
func buildVendored(path string) (*templatecompile.Compiled, *webtemplate.WebTemplate, *refusal) {
	opt, err := readOPTFile(path)
	if err != nil {
		return nil, nil, &refusal{stage: stageParser, err: err}
	}
	c, err := templatecompile.Compile(opt)
	if err != nil {
		return nil, nil, &refusal{stage: stageCompiler, err: err}
	}
	w, err := webtemplate.Build(c)
	if err != nil {
		return nil, nil, &refusal{stage: stageBuilder, err: err}
	}
	return c, w, nil
}

// collectNodes lists every node below the root.
func collectNodes(n *webtemplate.Node, out *[]*webtemplate.Node) {
	for _, ch := range n.Children {
		*out = append(*out, ch)
		collectNodes(ch, out)
	}
}

// unresolvedStep names the first path prefix rmpath stops resolving at, as
// OWNER.attr, so a failure points at the missing childrenAt case.
func unresolvedStep(root rm.Locatable, p string) string {
	segs := splitPath(p)
	var prefix strings.Builder
	owner, _ := rm.RMTypeName(root)
	for _, s := range segs {
		prefix.WriteString("/" + s.raw)
		items, err := rmpath.ItemsAtPath(root, prefix.String())
		if err != nil || len(items) == 0 {
			if s.pred != "" {
				return fmt.Sprintf("%s.%s, or its [%s] predicate", owner, s.attr, s.pred)
			}
			return owner + "." + s.attr
		}
		owner, _ = rm.RMTypeName(items[0])
	}
	return "no step"
}

// pathSeg is one segment of an aqlPath: its attribute, the node id or
// archetype id its predicate names (pred), and the predicate as written
// (whole), which also carries a REQ-111 name where the path pins one.
type pathSeg struct {
	raw, attr, pred, whole string
}

// splitPath splits an aqlPath at the slashes outside predicates and outside
// the quoted names they may carry, which can hold a slash or a bracket.
func splitPath(p string) []pathSeg {
	var out []pathSeg
	depth, start := 0, 0
	quoted := false
	p = strings.TrimPrefix(p, "/")
	flush := func(raw string) {
		s := pathSeg{raw: raw, attr: raw}
		if i := strings.IndexByte(raw, '['); i >= 0 && strings.HasSuffix(raw, "]") {
			s.attr, s.whole = raw[:i], raw[i+1:len(raw)-1]
			s.pred, _, _ = strings.Cut(s.whole, ",")
		}
		out = append(out, s)
	}
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case quoted && c == '\\':
			i++
		case c == '\'' && depth > 0:
			quoted = !quoted
		case quoted:
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '/' && depth == 0:
			flush(p[start:i])
			start = i + 1
		}
	}
	if start < len(p) {
		flush(p[start:])
	}
	return out
}

// barePath strips the REQ-111 name predicates (`[at0001,'Name']` →
// `[at0001]`), as the FLAT encoder does before it resolves a node: the
// instance built here is matched by archetype_node_id alone.
func barePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); {
		if p[i] == ',' && i+1 < len(p) && p[i+1] == '\'' {
			j := i + 2
			for j < len(p) {
				if p[j] == '\\' && j+1 < len(p) {
					j += 2
					continue
				}
				if p[j] == '\'' {
					j++
					break
				}
				j++
			}
			i = j
			continue
		}
		b.WriteByte(p[i])
		i++
	}
	return b.String()
}

// bareClass drops a generic parameter list: typereg and rminfo know each class
// by its bare BMM name.
func bareClass(name string) string {
	class, _, _ := strings.Cut(strings.TrimSpace(name), "<")
	return strings.TrimSpace(class)
}

// instanceAlong builds a COMPOSITION holding one object per segment of p, the
// node's aqlPath, each of the class the compiled template (or, off the
// compiled tree, the RM) gives that position, and each carrying the node id or
// archetype id its predicate names. A name the predicate pins chooses the
// compiled sibling but is not set on the object: rmpath resolves the bare path.
// The last object is the node's own value.
func instanceAlong(c *templatecompile.Compiled, rootType string, n *webtemplate.Node, p string) (rm.Locatable, error) {
	ctor, ok := typereg.Default.Lookup(bareClass(rootType))
	if !ok {
		return nil, fmt.Errorf("no registered RM class %q for the root", rootType)
	}
	root, ok := ctor().(rm.Locatable)
	if !ok {
		return nil, fmt.Errorf("the root %q is no LOCATABLE", rootType)
	}
	cur := reflect.ValueOf(root)
	cn := c.Root()
	segs := splitPath(p)
	for i, s := range segs {
		last := i == len(segs)-1
		owner, _ := rm.RMTypeName(cur.Interface())
		next := compiledChild(cn, s, last, n.RMType)
		class := ""
		switch {
		case last:
			class = bareClass(n.RMType)
		case next != nil:
			class = bareClass(next.RMTypeName())
		}
		if class == "" {
			declared, ok := rminfo.Default.AttributeRMType(owner, s.attr)
			if !ok {
				return nil, fmt.Errorf("%s declares no attribute %q", owner, s.attr)
			}
			class = bareClass(declared)
		}
		if _, derived := derivedAttributes[owner+"."+s.attr]; derived {
			return nil, errDerived{key: owner + "." + s.attr}
		}
		child, err := setAttr(cur, s.attr, class)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", owner, s.attr, err)
		}
		if s.pred != "" {
			identify(child, s.pred)
		}
		cur, cn = child, next
	}
	return root, nil
}

// compiledChild finds the compiled node a segment reaches from cn, or nil when
// the segment leaves the compiled tree (an in-context attribute the OPT does
// not constrain) or cannot be told apart from its siblings. A predicated
// segment reaches the child whose id and template-level name the Web Template
// spells as that predicate, so of named siblings sharing an id (two EVENTs
// 'First event' and 'Second event') it picks the one the path names.
func compiledChild(cn *templatecompile.CompiledNode, s pathSeg, last bool, leafType string) *templatecompile.CompiledNode {
	if cn == nil {
		return nil
	}
	a := cn.Attribute(s.attr)
	if a == nil {
		return nil
	}
	kids := a.Children()
	if s.pred != "" {
		for _, k := range kids {
			if (k.NodeID() == s.pred || k.ArchetypeID() == s.pred) && impl.NamePredicate(s.pred, k.NodeName()) == s.whole {
				return k
			}
		}
		return nil
	}
	if last {
		for _, k := range kids {
			if bareClass(k.RMTypeName()) == bareClass(leafType) {
				return k
			}
		}
	}
	if len(kids) == 1 {
		return kids[0]
	}
	return nil
}

// setAttr gives the struct owner points at a value of class at the RM attribute
// attr, and returns a pointer to that value so the next segment can descend
// into it.
func setAttr(owner reflect.Value, attr, class string) (reflect.Value, error) {
	s := owner.Elem()
	if s.Kind() != reflect.Struct {
		return reflect.Value{}, fmt.Errorf("owner is a %s, not an RM object", s.Kind())
	}
	f, ok := fieldByJSON(s.Type(), attr)
	if !ok {
		return reflect.Value{}, fmt.Errorf("%s has no field for the RM attribute", s.Type())
	}
	fv := s.FieldByIndex(f.Index)
	switch fv.Kind() {
	case reflect.Interface:
		v, err := concreteFor(fv.Type(), class)
		if err != nil {
			return reflect.Value{}, err
		}
		fv.Set(v)
		return v, nil
	case reflect.Pointer:
		// An earlier segment may have set it already (an ISM_TRANSITION's
		// careflow_step carries the transition's identity): keep that value.
		if !fv.IsNil() {
			return fv, nil
		}
		v := reflect.New(fv.Type().Elem())
		fv.Set(v)
		return v, nil
	case reflect.Slice:
		et := fv.Type().Elem()
		switch et.Kind() {
		case reflect.Interface:
			v, err := concreteFor(et, class)
			if err != nil {
				return reflect.Value{}, err
			}
			fv.Set(reflect.Append(fv, v))
			return v, nil
		case reflect.Pointer:
			v := reflect.New(et.Elem())
			fv.Set(reflect.Append(fv, v))
			return v, nil
		default:
			fv.Set(reflect.Append(fv, reflect.Zero(et)))
			return fv.Index(fv.Len() - 1).Addr(), nil
		}
	case reflect.String:
		fv.SetString("x")
		return fv.Addr(), nil
	default:
		// A struct held by value, or a scalar: the field already exists, and
		// rmpath hands a by-value attribute back whatever it holds.
		return fv.Addr(), nil
	}
}

// fieldByJSON finds the (possibly promoted) field whose JSON name is attr.
func fieldByJSON(t reflect.Type, attr string) (reflect.StructField, bool) {
	for _, f := range reflect.VisibleFields(t) {
		if f.Anonymous {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == attr {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

// concreteFor returns a new value of class that fits the interface type iface,
// or, when class is abstract or does not fit, of the first registered RM class
// (by name) that does.
func concreteFor(iface reflect.Type, class string) (reflect.Value, error) {
	if ctor, ok := typereg.Default.Lookup(class); ok {
		if v := reflect.ValueOf(ctor()); v.Type().AssignableTo(iface) {
			return v, nil
		}
	}
	for _, name := range slices.Sorted(slices.Values(typereg.Default.Names())) {
		ctor, _ := typereg.Default.Lookup(name)
		if v := reflect.ValueOf(ctor()); v.Type().AssignableTo(iface) {
			return v, nil
		}
	}
	return reflect.Value{}, fmt.Errorf("no registered RM class fits %s (wanted %s)", iface, cmp.Or(class, "any"))
}

// identify gives the object the identity a node-id predicate names: its
// archetype_node_id on a LOCATABLE, and on an ISM_TRANSITION, which carries no
// archetype_node_id, the careflow_step code rmpath matches instead.
func identify(v reflect.Value, pred string) {
	switch x := v.Interface().(type) {
	case *rm.IsmTransition:
		x.CareflowStep = &rm.DVCodedText{
			Value:        "step",
			DefiningCode: rm.CodePhrase{CodeString: pred, TerminologyID: rm.TerminologyID{Value: "local"}},
		}
	case rm.Locatable:
		if f := v.Elem().FieldByName("ArchetypeNodeID"); f.IsValid() && f.CanSet() {
			f.SetString(pred)
		}
	}
}
