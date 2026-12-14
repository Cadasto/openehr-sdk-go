package canxml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"reflect"
	"strings"

	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
)

// Canonical XML namespaces.
const (
	// NSDefault is the openEHR canonical-XML default namespace, which the
	// encoder writes unless [WithNamespace] asks for [NSv2].
	NSDefault = "http://schemas.openehr.org/v1"
	// NSv2 is the openEHR namespace ITS-XML Release 2.0.0 declares. The
	// decoder reads an element in it as one in [NSDefault], and the encoder
	// writes it when [WithNamespace] asks for it.
	NSv2 = "http://schemas.openehr.org/v2"
	// NSXSI is the XML Schema Instance namespace used to carry the
	// `xsi:type` polymorphic discriminator.
	NSXSI = "http://www.w3.org/2001/XMLSchema-instance"
)

// XSITypeAttrName returns the canonical attribute name for the
// `xsi:type` polymorphic discriminator. The Local is the literal
// "xsi:type" (with prefix-colon-suffix as a single Local token) so
// the stdlib encoding/xml encoder reproduces the canonical openEHR
// prefix instead of synthesising an auto-prefix from the namespace
// URI. The matching `xmlns:xsi="…"` declaration is emitted on the
// root by [Marshal] via [XSINamespaceDecl].
func XSITypeAttrName() xml.Name { return xml.Name{Local: "xsi:type"} }

// XSINamespaceDecl returns the canonical root-level xmlns:xsi
// declaration. Emitted by [Marshal] / [MarshalIndent] on the root
// element so descendants can carry `xsi:type="…"` with the
// canonical openEHR prefix.
func XSINamespaceDecl() xml.Attr {
	return xml.Attr{Name: xml.Name{Local: "xmlns:xsi"}, Value: NSXSI}
}

// BMMNamer is implemented by every concrete generated RM type. It
// returns the BMM class name used as the `xsi:type` value at
// polymorphic boundaries, the same identifier the type registry
// uses.
//
// Generated code asserts this interface inline at polymorphic
// emission sites; consumers rarely call it directly.
type BMMNamer interface {
	BMMName() string
}

// BMMNameOf extracts the BMM class discriminator from a value.
// It returns ("", false) when the value does not implement [BMMNamer],
// i.e. it is not a generated RM type. The encoder uses it at
// polymorphic boundaries to construct the `xsi:type` attribute.
func BMMNameOf(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	n, ok := v.(BMMNamer)
	if !ok {
		return "", false
	}
	return n.BMMName(), true
}

// EncoderOption configures an encode, through [Marshal] or [MarshalIndent].
// [WithNamespace] chooses the openEHR namespace the document is written in.
type EncoderOption func(*encoderConfig)

// encoderConfig holds the option-driven state of an encode. Kept unexported
// so the option list can grow without changing the encode signatures.
type encoderConfig struct {
	// namespace is the default namespace declared on the root
	// ([WithNamespace]).
	namespace string
}

// WithNamespace sets the openEHR namespace the encoder declares as the
// document's default namespace on the root element: [NSDefault], which the
// encoder writes when no option sets one, or [NSv2], the namespace ITS-XML
// Release 2.0.0 declares and its schemas validate against. The document is
// otherwise the same in either: the element names, their order, the
// attributes and the `xmlns:xsi` declaration do not change. Given any other
// value, [Marshal] and [MarshalIndent] write nothing and return an error
// wrapping [ErrNamespace] that does not quote the value. When several options
// set the namespace, the last one wins.
func WithNamespace(ns string) EncoderOption {
	return func(c *encoderConfig) { c.namespace = ns }
}

// encodeNamespace returns the namespace opts ask the encode to declare on
// the root, [NSDefault] when none sets one, skipping a nil option. It refuses
// a namespace other than the two openEHR ones.
func encodeNamespace(opts []EncoderOption) (string, error) {
	if len(opts) == 0 {
		return NSDefault, nil
	}
	c := encoderConfig{namespace: NSDefault}
	for _, o := range opts {
		if o != nil {
			o(&c)
		}
	}
	switch c.namespace {
	case NSDefault, NSv2:
		return c.namespace, nil
	}
	return "", fmt.Errorf("canxml: %w: WithNamespace accepts only NSDefault (%s) or NSv2 (%s)", ErrNamespace, NSDefault, NSv2)
}

// Marshal returns the canonical XML encoding of v. v must be a
// pointer to a generated RM type that implements [xml.Marshaler]
// (every concrete RM class generated under openehr/rm/ does so).
//
// Output is compact (no insignificant whitespace) so byte-equality
// tests are stable. Use [MarshalIndent] for human inspection only;
// indented output is not a round-trip-stable form.
//
// The root element takes the lower-cased name of v's BMM class, such as
// `composition`, except where the class's ITS-XML schema declares a global
// element of another name for its type: an AOM 1.4 OPERATIONAL_TEMPLATE is
// written as `template`, as `Template.xsd` names it.
//
// The root declares the default namespace [NSDefault], or [NSv2] when opts
// ask for it with [WithNamespace], and `xmlns:xsi`. At the root, the encoder
// does not emit `xsi:type`, because the caller already knows the concrete
// type. Polymorphic descendants carry `xsi:type` at every concrete value
// boundary inside the document.
func Marshal(v any, opts ...EncoderOption) ([]byte, error) {
	return marshal(v, false, "", "", opts)
}

// MarshalIndent is like [Marshal] but applies prefix and indent to
// each element. Use it for human inspection only; byte-stability tests
// compare against compact [Marshal] output. opts are those [Marshal] takes.
func MarshalIndent(v any, prefix, indent string, opts ...EncoderOption) ([]byte, error) {
	return marshal(v, true, prefix, indent, opts)
}

// marshal is [Marshal], and [MarshalIndent] when indented is true.
func marshal(v any, indented bool, prefix, indent string, opts []EncoderOption) ([]byte, error) {
	ns, err := encodeNamespace(opts)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, fmt.Errorf("canxml: %w: nil value", ErrInvalidShape)
	}
	m, ok := v.(xml.Marshaler)
	if !ok {
		return nil, fmt.Errorf("canxml: %w: %T does not implement xml.Marshaler", ErrInvalidShape, v)
	}
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	if indented {
		enc.Indent(prefix, indent)
	}
	start := rootStartElement(v, ns)
	if err := m.MarshalXML(enc, start); err != nil {
		return nil, err
	}
	if err := enc.Flush(); err != nil {
		return nil, fmt.Errorf("canxml: flush: %w", err)
	}
	return buf.Bytes(), nil
}

// rootStartElement builds the canonical root xml.StartElement for v.
// The element local name is the global element the class's ITS-XML
// schema declares for its type, where its generated package registered
// one, such as `template`, and otherwise the
// snake-cased BMM class name (e.g. `dv_quantity`), which matches the
// canjson key convention. The default namespace ns, [NSDefault] or
// [NSv2], is declared on the root via an explicit `xmlns` attribute (rather
// than the Name.Space slot, which auto-decorates child elements with
// the openEHR namespace prefix), plus `xmlns:xsi` so descendants can
// carry `xsi:type` with the canonical prefix.
//
// No `xsi:type` attribute is set at the root: the caller already
// knows the concrete type they handed in. Polymorphic descendants
// receive `xsi:type` from their parents.
func rootStartElement(v any, ns string) xml.StartElement {
	local := ""
	if n, ok := v.(BMMNamer); ok {
		local = rootElementName(n.BMMName())
	}
	n := 2
	if _, ok := v.(locatable); ok {
		n = 3 // room for the archetype_node_id its MarshalXML appends
	}
	attrs := make([]xml.Attr, 2, n)
	attrs[0] = xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: ns}
	attrs[1] = XSINamespaceDecl()
	return xml.StartElement{Name: xml.Name{Local: local}, Attr: attrs}
}

// ElementName converts a BMM class or property name to its canonical
// XML element local name. BMM class names are upper-snake_case
// (DV_QUANTITY); property names are already lower-snake_case
// (magnitude_status). Both are lower-cased verbatim, so the snake_case
// shape is identical to canjson JSON keys.
func ElementName(bmmName string) string {
	return strings.ToLower(bmmName)
}

// EncodePoly writes one polymorphic child element to e. The element
// is wrapped under local name `name`, with `xsi:type="<BMMName>"`
// as its first attribute, then v's [xml.Marshaler] body. v must
// implement both [BMMNamer] (every concrete generated RM type does)
// and [xml.Marshaler].
//
// Generator-emitted MarshalXML methods call this at every
// polymorphic field boundary; consumers rarely need it. Nil values
// are emitted as absent (no element written). A nil-interface that
// boxes a typed-nil pointer (`var p *T = nil; var i I = p`) is also
// treated as absent.
//
// A nil e is refused, whatever v is, with an error wrapping
// [typereg.ErrNilArgument] that names the element.
func EncodePoly(e *xml.Encoder, name string, v any) error {
	if e == nil {
		return nilArgument("EncodePoly", "e", name)
	}
	if isNilValue(v) {
		return nil
	}
	bn, m, ok := bmmNamerAndMarshaler(v)
	if !ok {
		return fmt.Errorf("canxml: EncodePoly %s: %T does not implement BMMNamer/xml.Marshaler", name, v)
	}
	// A LOCATABLE's MarshalXML appends its archetype_node_id: leave it room.
	// The slice is v's to keep, as encoding/xml's own start elements are.
	n := 1
	if _, ok := m.(locatable); ok {
		n = 2
	}
	attrs := make([]xml.Attr, 1, n)
	attrs[0] = xml.Attr{Name: XSITypeAttrName(), Value: bn.BMMName()}
	start := xml.StartElement{Name: xml.Name{Local: name}, Attr: attrs}
	return m.MarshalXML(e, start)
}

// nilArgument is the refusal of a nil arg, an encoder or a decoder, handed to
// the helper fn for the element named name. It wraps [typereg.ErrNilArgument],
// so a caller matches it with errors.Is instead of recovering a panic. Its
// text takes forms a [DecodeError] writes out, which leaves out any other.
func nilArgument(fn, arg, name string) error {
	return fmt.Errorf("canxml: <%s>: %w: %s for canxml.%s", name, typereg.ErrNilArgument, arg, fn)
}

// locatable is implemented by every generated LOCATABLE class, whose
// MarshalXML adds the archetype_node_id attribute to its start element.
type locatable interface {
	IsArchetypeRoot() bool
}

// bmmNamerAndMarshaler resolves v to its (BMMNamer, xml.Marshaler)
// pair, accounting for the pointer-vs-value method-set gap. Generated
// RM types declare BMMName / MarshalXML on the pointer receiver, so a
// value-T encoded via a generic instantiation (e.g.
// `DVInterval[DVQuantity].Lower` where Lower is `DVQuantity` by
// value) fails a direct `v.(BMMNamer)` assertion. The fallback path
// builds an addressable copy via reflect.New and asserts on the
// resulting pointer — purely for read-only marshalling, so the
// copy's lack of write-back to the caller is harmless.
//
// This is NOT `xsi:type` dispatch (that stays registry-driven per
// REQ-040 / [typereg.Default]); see canxml/doc.go § Polymorphic
// dispatch for the package-level note positioning this fallback as
// an interop adapter for the codegen's generic-receiver shape, not
// a polymorphism mechanism.
func bmmNamerAndMarshaler(v any) (BMMNamer, xml.Marshaler, bool) {
	if bn, ok := v.(BMMNamer); ok {
		if m, ok := v.(xml.Marshaler); ok {
			return bn, m, true
		}
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Struct {
		cp := reflect.New(rv.Type())
		cp.Elem().Set(rv)
		p := cp.Interface()
		if bn, ok := p.(BMMNamer); ok {
			if m, ok := p.(xml.Marshaler); ok {
				return bn, m, true
			}
		}
	}
	return nil, nil, false
}

// isNilValue reports whether v is a nil interface or a non-nil
// interface boxing a typed nil pointer / slice / map / channel /
// func. Used by [EncodePoly] to omit absent polymorphic fields.
func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		return rv.IsNil()
	}
	return false
}
