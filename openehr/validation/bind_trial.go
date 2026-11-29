package validation

// bind_trial.go: binding a value among the children of one binding tier, or
// an item of a list among those of one rank, by walking it under each child
// in turn (REQ-102 Structural — alternatives, Structural — binding items). A
// trial is part of the one walk (engine.go): it counts toward the limits,
// and what a trial under a child the value does not bind to found is
// withdrawn from the walk's records (REQ-171 One walk).

import (
	"slices"

	tcimpl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
)

// walkMark is how far the walk's records reach at one point: the issues, the
// issues the cap left out ([findings].omitted), the refusals, the members a
// decode's report named that the walk read as absent, the coverage entries,
// the stops, reported or not, the values refuted by a decided verdict, the
// classes visited and the `required` reported at an absent part of a
// judgement the walk holds ([findings].hits). A trial returns the records to
// its mark when what it found is withdrawn.
type walkMark struct {
	issues, omitted, refused, absent, external, notInRM, stoppedAt, depthCuts, refuted, hits int
	depthStopped                                                                             bool
	visited                                                                                  indexSet
}

// mark returns how far the walk's records reach now.
func (e *engine) mark() walkMark {
	return walkMark{
		issues:       len(e.found.issues),
		omitted:      e.found.omitted,
		refused:      len(e.refused),
		absent:       len(e.absent),
		external:     len(e.external),
		notInRM:      len(e.notInRM),
		stoppedAt:    len(e.stoppedAt),
		depthCuts:    e.depthCuts,
		refuted:      e.refuted,
		depthStopped: e.depthStopped,
		visited:      slices.Clone(e.found.visited),
		hits:         len(e.found.hits),
	}
}

// rollback withdraws everything the walk recorded since m. The visits stay
// counted.
func (e *engine) rollback(m walkMark) {
	e.truncate(m)
	e.stoppedAt = e.stoppedAt[:m.stoppedAt]
	e.depthCuts = m.depthCuts
	e.refuted = m.refuted
	e.depthStopped = m.depthStopped
}

// truncate withdraws the issues, those the cap left out included, the
// refusals, the members read as absent, the coverage entries, the classes
// visited and the `required` noted at the parts of a held judgement the walk
// recorded since m, its stops apart.
func (e *engine) truncate(m walkMark) {
	clear(e.found.issues[m.issues:])
	e.found.issues = e.found.issues[:m.issues]
	e.found.omitted = m.omitted
	e.refused = e.refused[:m.refused]
	e.absent = e.absent[:m.absent]
	e.external = e.external[:m.external]
	e.notInRM = e.notInRM[:m.notInRM]
	e.found.visited = append(e.found.visited[:0], m.visited...)
	e.found.hits = e.found.hits[:m.hits]
}

// walkSegment is what the walk recorded during one trial, set aside while
// the walk tries the next child.
type walkSegment struct {
	issues                                      []Issue
	refused, absent, external, notInRM, stopped []string
	hits                                        []heldHit
	omitted, depthCuts, refuted                 int
	depthStopped                                bool
	visited                                     indexSet
}

// setAside withdraws what the walk recorded since m and returns it, so that
// [engine.restore] can record it again.
func (e *engine) setAside(m walkMark) walkSegment {
	s := walkSegment{
		issues:       slices.Clone(e.found.issues[m.issues:]),
		refused:      slices.Clone(e.refused[m.refused:]),
		absent:       slices.Clone(e.absent[m.absent:]),
		external:     slices.Clone(e.external[m.external:]),
		notInRM:      slices.Clone(e.notInRM[m.notInRM:]),
		stopped:      slices.Clone(e.stoppedAt[m.stoppedAt:]),
		hits:         slices.Clone(e.found.hits[m.hits:]),
		omitted:      e.found.omitted - m.omitted,
		depthCuts:    e.depthCuts - m.depthCuts,
		refuted:      e.refuted - m.refuted,
		depthStopped: e.depthStopped,
		visited:      slices.Clone(e.found.visited),
	}
	e.rollback(m)
	return s
}

// restore records s again, at the mark it was set aside from, which the walk
// has returned to.
func (e *engine) restore(s walkSegment) {
	e.found.issues = append(e.found.issues, s.issues...)
	e.refused = append(e.refused, s.refused...)
	e.absent = append(e.absent, s.absent...)
	e.external = append(e.external, s.external...)
	e.notInRM = append(e.notInRM, s.notInRM...)
	e.stoppedAt = append(e.stoppedAt, s.stopped...)
	e.found.hits = append(e.found.hits, s.hits...)
	e.found.omitted += s.omitted
	e.depthCuts += s.depthCuts
	e.refuted += s.refuted
	e.depthStopped = s.depthStopped
	e.found.visited = append(e.found.visited[:0], s.visited...)
}

// keepStops withdraws what the walk recorded since m, the `max_depth` and
// `max_nodes` issues and their stops excepted. The visit limit ended the walk
// inside a trial, so no binding was decided there. The cap leaves out no
// stop, so every issue it left out since m is withdrawn too.
func (e *engine) keepStops(m walkMark) {
	kept := e.found.issues[:m.issues]
	for _, iss := range e.found.issues[m.issues:] {
		if iss.Code == "max_depth" || iss.Code == "max_nodes" {
			kept = append(kept, iss)
		}
	}
	clear(e.found.issues[len(kept):])
	e.found.issues = kept
	e.truncate(walkMark{
		issues:   len(kept),
		omitted:  m.omitted,
		refused:  m.refused,
		absent:   m.absent,
		external: m.external,
		notInRM:  m.notInRM,
		visited:  m.visited,
		hits:     m.hits,
	})
}

// validatesSince reports whether the walk recorded no error finding since m,
// nothing that makes [Result.OK] false, the depth limit stopped it nowhere
// since m, and no decided verdict refuted a value it did not walk again since
// m. A stop of the depth limit is reported once per walk, so one an earlier
// part of the walk reported leaves none to report since m; the count of
// stops tells it all the same. A refuted value's walk would have recorded an
// error finding or a stop ([engine.walk]). Every issue the walk reports is
// an error, so one the cap left out since m counts as one.
func (e *engine) validatesSince(m walkMark) bool {
	return e.depthCuts == m.depthCuts && e.refuted == m.refuted && e.found.omitted == m.omitted &&
		!slices.ContainsFunc(e.found.issues[m.issues:], func(iss Issue) bool { return iss.Severity == Error })
}

// trialKey is a node of the walk, its path apart, at which the walk tries a
// value under a child: the value, held by pointer ([hasIdentity]), the RM
// type it is read as, its role, its depth, the child, and the node of the
// call's report of missing members that stands for it ([WithMissing]), nil
// in a call with none, since the report changes how the value is read.
// Whether the value validates there depends on nothing else, its path only
// naming where its findings are, so the walk decides it once per key
// ([engine.verdicts]). Nor does it depend on the values the walk is inside
// ([engine].ancestry): a value that reaches one of them lies on a cycle, so
// wherever the walk meets it, its walk reports `cyclic_value`, an error, or
// stops at the depth limit first, which fails the trial as well.
type trialKey struct {
	value   any
	rmType  string
	role    floorRole
	depth   int
	bound   *tcimpl.CompiledNode
	missing *missingNode
}

// verdict returns whether the value of n validates under n.bound, with
// decided set where a trial has decided it for n's key ([trialKey]). A value
// held by value has no identity the walk can recognise again, so its verdict
// is never decided before its trial.
func (e *engine) verdict(n engineNode) (validates, decided bool) {
	if e.verdicts == nil || !hasIdentity(n.value) {
		return false, false
	}
	validates, decided = e.verdicts[trialKey{value: n.value, rmType: n.rmType, role: n.role, depth: n.depth, bound: n.bound, missing: n.missing}]
	return validates, decided
}

// decide records whether the value of n, tried under n.bound, validates, for
// [engine.verdict] to return wherever the walk meets n's key again in this
// call. A value held by value is not recorded. The walk records one verdict
// per trial it runs, so what it holds is bounded by what it walks.
func (e *engine) decide(n engineNode, validates bool) {
	if !hasIdentity(n.value) {
		return
	}
	if e.verdicts == nil {
		e.verdicts = make(map[trialKey]bool)
	}
	e.verdicts[trialKey{value: n.value, rmType: n.rmType, role: n.role, depth: n.depth, bound: n.bound, missing: n.missing}] = validates
}

// bindAmong binds a value to one of candidates, the children of one binding
// tier or rank, in OPT order, and returns the child (REQ-102). room reports
// whether the candidate at an index has room for the value, the occurrences
// of a list item's child; nil gives every candidate room, as for the value
// of a single-valued attribute. at is the value's node, its bound child
// apart, and trial walks it under a candidate, set as its bound child.
//
// The value binds to the first candidate that has room and under which it
// validates, the walk under it recording no error finding and stopping
// nowhere at the depth limit ([engine.validatesSince]); failing that, to the
// first that has room; failing that, to the first. Only where two or more
// candidates have room is a trial needed; otherwise the value binds to the
// one with room, or to the first, and bindAmong walks nothing.
//
// With keep, the walk under the bound candidate stays recorded: the trial
// that validated, or, where none did, the trial under the first candidate
// with room, set aside while the others ran. So a value under k candidates
// costs at most k walks. Without keep, every trial is withdrawn and the
// caller walks the value under the bound candidate itself, which it does
// for a list item, whose path waits on the binding of the items beside it.
// What a trial under a candidate the value does not bind to recorded is
// withdrawn in both cases; its visits stay counted.
//
// A trial decides a verdict ([engine.decide]), and a candidate whose verdict
// is decided is not tried again: one under which the value validates binds
// it at once, walked with keep and not without, and one under which it does
// not is passed over, to be walked at the end with keep should no candidate
// validate it. A trial without keep runs withdrawn whole
// ([engine].withdrawn), so a value inside it whose verdict is decided is not
// walked at all ([engine.walk]).
//
// Where the visit limit ends the walk inside a trial, no binding is decided:
// bindAmong withdraws what the trials recorded, the `max_depth` and
// `max_nodes` issues of the trial the walk ended in excepted, and returns
// nil.
func (e *engine) bindAmong(candidates []*tcimpl.CompiledNode, room func(int) bool, at engineNode, trial func(engineNode), keep bool) *tcimpl.CompiledNode {
	first, withRoom := -1, 0
	for i := range candidates {
		if room == nil || room(i) {
			if first < 0 {
				first = i
			}
			withRoom++
		}
	}
	switch withRoom {
	case 0:
		return candidates[0]
	case 1:
		return candidates[first]
	}
	var firstFound *walkSegment
	for i, c := range candidates {
		if room != nil && !room(i) {
			continue
		}
		n := at
		n.bound = c
		validates, decided := e.verdict(n)
		switch {
		case decided && validates && keep:
			trial(n) // the walk under the bound candidate, whose records stay
		case !decided:
			m := e.mark()
			e.try(n, trial, keep)
			if e.stopped {
				e.keepStops(m)
				return nil
			}
			validates = e.validatesSince(m)
			e.decide(n, validates)
			switch {
			case validates && keep:
				// The trial was the kept walk: its records stay as they are.
			case keep && i == first:
				s := e.setAside(m)
				firstFound = &s
			default:
				e.rollback(m)
			}
		}
		if validates {
			return c
		}
	}
	if keep {
		if firstFound != nil {
			e.restore(*firstFound)
		} else {
			n := at
			n.bound = candidates[first]
			trial(n) // passed over by its verdict: the walk whose findings stay
		}
	}
	return candidates[first]
}

// try runs trial on n, withdrawn whole ([engine].withdrawn) without keep.
func (e *engine) try(n engineNode, trial func(engineNode), keep bool) {
	if keep {
		trial(n)
		return
	}
	e.withdrawn++
	trial(n)
	e.withdrawn--
}

// bindItems binds each of the items of r, the multi-valued attribute a of
// node n as the walk read it, to one of children, the attribute's OPT
// children, and returns for each item the child it binds to, nil when none
// does, and whether it binds by its archetype_node_id ([bindsByNodeID]):
// two runs it pushes onto the engine's binding stacks ([engine].bindings),
// which the caller drops. An item binds among the children of its rank
// ([itemRank]): a rank of one binds it to that child. Where an item's rank
// holds two or more children, [engine.bindRanked] rebinds the items of
// ranks of two or more, in item order, by [engine.bindAmong]. The walk at
// attrPath, in role, is where those trials run. Where the visit limit ends
// the walk inside a trial, bindItems returns with the walk stopped and the
// binding not decided.
func (e *engine) bindItems(n *engineNode, a *engineAttr, children []*tcimpl.CompiledNode, r *attrReading, attrPath issuePath, role floorRole) (bound []*tcimpl.CompiledNode, byNodeID []bool) {
	items := r.items
	bound = pushRun(&e.bindings, len(items))
	byNodeID = pushRun(&e.byNodeID, len(items))
	// The type the compile reads the bound node as, so an untyped one is
	// read as the type of the attribute that holds it (REQ-111).
	parent := tcimpl.ReadAsRMType(n.bound)
	var buf [8]*tcimpl.CompiledNode
	ranked := false
	for i, item := range items {
		byNodeID[i] = bindsByNodeID(item, parent, a.name)
		rank := itemRank(buf[:0], children, item, byNodeID[i])
		if len(rank) > 0 {
			bound[i] = rank[0]
		}
		ranked = ranked || len(rank) > 1
	}
	if ranked {
		e.bindRanked(n, a, children, r, bound, byNodeID, attrPath, role)
	}
	return bound, byNodeID
}

// bindRanked rebinds, in item order, each of the items of r whose rank holds
// two or more children by [engine.bindAmong], counting per child the items
// bound to it before, so that a child has room while that count is below its
// occurrences upper bound ([hasRoom]); the counts are a run on the engine's
// counts stack ([engine].counts), dropped once the items are bound. bound
// holds each item bound to the first child of its rank, and comes back with
// the binding, written after the trials that walk below it; byNodeID holds
// how each item binds. Each trial walks the item at the path the shared path
// rule writes for it under that first binding, against the child tried; the
// trials are withdrawn, and the caller walks each item once its binding,
// and so its path, is known. Where the visit limit ends the walk inside the
// trials of an item, that path is not one the item has, and would change
// with the limit: the stops kept from the trial are reported at attrPath,
// the path of the list ([engine.stopAt]).
func (e *engine) bindRanked(n *engineNode, a *engineAttr, children []*tcimpl.CompiledNode, r *attrReading, bound []*tcimpl.CompiledNode, byNodeID []bool, attrPath issuePath, role floorRole) {
	items := r.items
	from, countsFrom := len(e.preds), len(e.counts)
	e.preds = appendBoundPredicates(e.preds, items, bound, a.shape == shapeHash)
	counts := pushRun(&e.counts, len(children))
	var buf [8]*tcimpl.CompiledNode
	for i, item := range items {
		rank := itemRank(buf[:0], children, item, byNodeID[i])
		if len(rank) > 1 {
			at := engineNode{value: item, rmType: runtimeRMType(item, a.rmType), path: e.path.item(attrPath, e.preds[from+i]), role: role, depth: n.depth + 1, missing: r.itemMissing(i)}
			issues, stops := len(e.found.issues), len(e.stoppedAt)
			bound[i] = e.bindAmong(rank, func(j int) bool { return hasRoom(rank[j], counts[slices.Index(children, rank[j])]) }, at, e.walk, false)
			if e.stopped {
				e.stopAt(issues, stops, attrPath)
				break
			}
		}
		if bound[i] != nil {
			counts[slices.Index(children, bound[i])]++
		}
	}
	e.preds = e.preds[:from]
	e.counts = e.counts[:countsFrom]
}

// pushRun appends a run of n zero values to the stack *s and returns the
// run, capped at its end, for the caller to drop by truncating *s to the
// length it had before ([engine].bindings).
func pushRun[T any](s *[]T, n int) []T {
	from := len(*s)
	*s = append(*s, make([]T, n)...)
	end := len(*s)
	return (*s)[from:end:end]
}

// stopAt reports at the path at the issues the walk recorded from position
// issues on, and the stops from position stops on: the `max_depth` and
// `max_nodes` issues [engine.bindAmong] kept from the trial of a list item in
// which the visit limit ended the walk, and their stops.
func (e *engine) stopAt(issues, stops int, at issuePath) {
	path := at.String()
	for i := issues; i < len(e.found.issues); i++ {
		e.found.issues[i].Path = path
	}
	for i := stops; i < len(e.stoppedAt); i++ {
		e.stoppedAt[i] = path
	}
}
