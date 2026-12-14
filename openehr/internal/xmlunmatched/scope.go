package xmlunmatched

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
)

// scope holds the namespace prefixes declared on the elements open at a
// reader's last token, so that a prefix written in an attribute value, such
// as the `xs` of `xsi:type="xs:string"`, can be resolved where the attribute
// stands. bindings holds every declaration of the open elements in document
// order, and marks the length bindings had as each open element opened.
type scope struct {
	bindings []binding
	marks    []int
}

// binding is one namespace declaration: `xmlns:prefix="uri"`.
type binding struct {
	prefix, uri string
}

// open records the element whose attributes are attrs as opened, with the
// prefixes it declares, and returns attrs without its namespace declarations,
// attrs itself when it holds none.
func (s *scope) open(attrs []xml.Attr) []xml.Attr {
	s.marks = append(s.marks, len(s.bindings))
	decls := false
	for _, a := range attrs {
		switch {
		case a.Name.Space == "xmlns":
			s.bindings = append(s.bindings, binding{prefix: a.Name.Local, uri: a.Value})
			decls = true
		case isNamespaceDecl(a.Name):
			decls = true
		}
	}
	if !decls {
		return attrs
	}
	return withoutNamespaceDecls(attrs)
}

// close records the innermost open element as closed, dropping the prefixes it
// declared. They are cleared as they go, so the room bindings keeps for a
// later element holds no prefix or namespace from the input meanwhile.
func (s *scope) close() {
	n := len(s.marks)
	if n == 0 {
		return
	}
	clear(s.bindings[s.marks[n-1]:])
	s.bindings = s.bindings[:s.marks[n-1]]
	s.marks = s.marks[:n-1]
}

// lookup returns the namespace prefix is bound to by the innermost declaration
// in scope, and false when no open element declares it.
func (s *scope) lookup(prefix string) (string, bool) {
	for _, b := range slices.Backward(s.bindings) {
		if b.prefix == prefix {
			return b.uri, true
		}
	}
	return "", false
}

var (
	// scoped maps the decoder of each scoped decode in progress to the reader
	// that keeps its namespace scope, for exactly as long as that decode runs.
	scoped sync.Map // *xml.Decoder → *trackingReader
	// scoping counts the scoped decodes in progress. While it is zero no
	// decoder is registered, and [LookupPrefix] skips the lookup.
	scoping atomic.Int64
)

// Scope keeps the namespace prefixes declared on the elements a decode opens,
// so that [LookupPrefix] resolves a prefix written in an attribute value, for a
// decode that applies no policy for unmatched content: one through its decoder
// behaves as one through a plain encoding/xml decoder does, but for depth. It
// follows the open elements, so that it refuses an element nested deeper than
// the limit [Scope.LimitDepth] sets, or than encoding/xml's own, with a
// refusal that names the element's path, and an element in the second openEHR
// namespace of a value (see "One openEHR namespace" in the package
// documentation). A Scope serves one decoder, from one goroutine at a time.
type Scope struct {
	reader *trackingReader
	// maxDepth is the depth limit [Scope.LimitDepth] set; 0 for none.
	maxDepth int
	// observe is the function [Scope.ObserveTokens] set; nil for none.
	observe func(xml.Token)
}

// LimitDepth makes the decodes through the decoder [Scope.NewDecoder] returns
// next refuse an element nested deeper than n, as [Tracker.LimitDepth] says,
// and the refusal comes back on its own. n <= 0 sets no limit, the default.
func (s *Scope) LimitDepth(n int) { s.maxDepth = max(n, 0) }

// ObserveTokens passes fn each token the decoder [Scope.NewDecoder] returns
// next reads from its source, as [Tracker.ObserveTokens] says.
func (s *Scope) ObserveTokens(fn func(xml.Token)) { s.observe = fn }

// NewDecoder returns a decoder that reads canonical XML from r and keeps the
// namespace scope of every element it opens in s. Decode values from it with
// [Scope.Decode].
func (s *Scope) NewDecoder(r io.Reader) *xml.Decoder {
	// The reader follows the open elements, for the depth and the path of a
	// refusal, in a tracker no decoder is registered with: the generated
	// decoders find no policy, and the decode stays untracked.
	t := NewTracker(nil, false)
	t.LimitDepth(s.maxDepth)
	t.ObserveTokens(s.observe)
	s.reader = &trackingReader{src: xml.NewDecoder(r), t: t}
	return xml.NewTokenDecoder(s.reader)
}

// Namespace returns the openEHR namespace the elements of the value s's
// decoder decoded last use, as [Tracker.Namespace] does.
func (s *Scope) Namespace() string { return s.reader.t.Namespace() }

// Decode decodes the next value of dec, a decoder from [Scope.NewDecoder],
// into v, with dec registered meanwhile, so that [LookupPrefix] finds the
// prefixes in scope. The depth counts from the root of that value, and a
// depth refusal comes back on its own, outside the dispatch envelopes it
// passed through.
func (s *Scope) Decode(dec *xml.Decoder, v any) error {
	t := s.reader.t
	t.reset()
	scoping.Add(1)
	scoped.Store(dec, s.reader)
	defer func() {
		scoped.Delete(dec)
		scoping.Add(-1)
	}()
	return t.alone(dec.Decode(v))
}

// LookupPrefix returns the namespace prefix is bound to where the attributes
// of start stand, start being the element the decoder read last: the
// declaration on start itself, or else the innermost one on an element around
// it. bound is false when no declaration in scope binds prefix. known is false
// when dec cannot tell the declarations of the elements around start, a plain
// encoding/xml decoder's, and start does not declare prefix itself; uri and
// bound are then meaningless.
//
// A tracked decode and a scoped one ([Scope]) know every declaration in
// scope.
func LookupPrefix(dec *xml.Decoder, start xml.StartElement, prefix string) (uri string, bound, known bool) {
	for _, a := range start.Attr {
		if a.Name.Space == "xmlns" && a.Name.Local == prefix {
			return a.Value, true, true
		}
	}
	if dec == nil {
		return "", false, false
	}
	if r := readerOf(dec); r != nil {
		uri, bound = r.scope.lookup(prefix)
		return uri, bound, true
	}
	return "", false, false
}

// readerOf returns the reader that keeps the namespace scope of dec, a tracked
// or scoped decode's decoder, and nil for any other decoder.
func readerOf(dec *xml.Decoder) *trackingReader {
	if t := trackerOf(dec); t != nil {
		return t.reader
	}
	if scoping.Load() == 0 {
		return nil
	}
	if r, ok := scoped.Load(dec); ok {
		return r.(*trackingReader)
	}
	return nil
}

// errUnresolvedPrefix is the refusal of an `xsi:type` whose prefix a decode
// through a plain encoding/xml decoder cannot resolve: the element does not
// declare it, and the decoder does not tell the declarations of the elements
// around it. It wraps typereg.ErrUnknownType, so a caller of the generated
// decoders that reads through its own encoding/xml decoder sees an unknown
// type; [Unmarshal] decodes the document again through a decoder that keeps
// the namespace scope instead ([IsUnresolvedPrefix]).
var errUnresolvedPrefix = fmt.Errorf("%w: the prefix of the discriminator is declared on no element this decode can see", typereg.ErrUnknownType)

// UnresolvedPrefix returns the refusal of an `xsi:type` whose prefix the
// decode cannot resolve, after [LookupPrefix] answered that it does not know
// the declarations in scope.
func UnresolvedPrefix() error { return errUnresolvedPrefix }

// IsUnresolvedPrefix reports whether err holds the refusal of an `xsi:type`
// whose prefix the decode could not resolve ([UnresolvedPrefix]).
func IsUnresolvedPrefix(err error) bool { return errors.Is(err, errUnresolvedPrefix) }

// errUnscopedNamespace is the refusal of an element in [NSOpenEHRv2] by a
// decode through a plain encoding/xml decoder, which follows no element and so
// cannot hold a value to one openEHR namespace. It wraps [ErrNamespace], so a
// caller of the generated decoders that reads through its own encoding/xml
// decoder sees a namespace it cannot read; [Unmarshal] and canxml's stream
// decoder decode the value again through a decoder that follows the elements
// instead ([IsUnscopedNamespace]).
var errUnscopedNamespace = fmt.Errorf("%w: an element in %s needs a decode that follows the elements, to hold the value to one openEHR namespace", ErrNamespace, NSOpenEHRv2)

// IsUnscopedNamespace reports whether err holds the refusal of an element in
// [NSOpenEHRv2] by a decode that follows no element.
func IsUnscopedNamespace(err error) bool { return errors.Is(err, errUnscopedNamespace) }
