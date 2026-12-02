package aql

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
)

// ResultSet is the openEHR REST RESULT_SET shape (Query API).
//
// It is read by the decoder it is handed. Through encoding/json/v2, and so
// through the query client, member names match exactly and duplicate names
// and invalid UTF-8 are refused; through v1 encoding/json, names match
// case-insensitively and v1 reads duplicates and invalid UTF-8 its own way.
type ResultSet struct {
	Meta    ResultMeta     `json:"meta"`
	Name    string         `json:"name,omitempty"`
	Q       string         `json:"q,omitempty"`
	Columns []Column       `json:"columns,omitempty"`
	Rows    [][]ResultCell `json:"rows"`
	// Extras holds each top-level member that matches no field above, with
	// its value as the document wrote it (a null value included). It is nil
	// when there is no such member. Encoding a ResultSet leaves it out.
	Extras map[string]json.RawMessage `json:"-"`
}

// ResultMeta carries RESULT_SET metadata (_type, _created, …). Its member
// names are read as [ResultSet] describes.
type ResultMeta struct {
	Href          string `json:"_href,omitempty"`
	Type          string `json:"_type,omitempty"`
	SchemaVersion string `json:"_schema_version,omitempty"`
	Created       string `json:"_created,omitempty"`
	Generator     string `json:"_generator,omitempty"`
	ExecutedAQL   string `json:"_executed_aql,omitempty"`
	// Extras holds each meta member that matches no field above, with its
	// value as the document wrote it. It is nil when there is no such member.
	Extras map[string]json.RawMessage `json:"-"`
}

// Column describes one result column (name + optional archetype path).
type Column struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// ResultCell is one cell in a result row (JSON-decoded as any).
type ResultCell = any

// resultSetFields is [ResultSet] with Extras as the decoder's fallback for
// every member no other field matches. Its fields match ResultSet's in name,
// order and type, so a conversion copies one into the other.
type resultSetFields struct {
	Meta    ResultMeta                 `json:"meta"`
	Name    string                     `json:"name,omitempty"`
	Q       string                     `json:"q,omitempty"`
	Columns []Column                   `json:"columns,omitempty"`
	Rows    [][]ResultCell             `json:"rows"`
	Extras  map[string]json.RawMessage `json:",embed"`
}

// resultMetaFields is [ResultMeta] with Extras as the decoder's fallback.
type resultMetaFields struct {
	Href          string                     `json:"_href,omitempty"`
	Type          string                     `json:"_type,omitempty"`
	SchemaVersion string                     `json:"_schema_version,omitempty"`
	Created       string                     `json:"_created,omitempty"`
	Generator     string                     `json:"_generator,omitempty"`
	ExecutedAQL   string                     `json:"_executed_aql,omitempty"`
	Extras        map[string]json.RawMessage `json:",embed"`
}

// noCallerUnmarshalers replaces the unmarshal hooks a caller passed to the
// decode: they are meant for the caller's own types, and the members of a
// result set are read as the document wrote them.
//
// The replacement holds one hook, for a type no result set contains, rather
// than none: in Go 1.27 jsonv2.WithUnmarshalers(nil) stores a typed nil that
// the decoder dereferences when it reads a JSON value into an any, so every
// result cell would panic under v2 options.
var noCallerUnmarshalers = jsonv2.WithUnmarshalers(jsonv2.UnmarshalFromFunc(
	func(*jsontext.Decoder, *noResultMember) error { return errors.ErrUnsupported },
))

// noResultMember is a type no result set contains.
type noResultMember struct{}

// UnmarshalJSONFrom decodes the result set from dec in one pass and replaces
// the receiver with what it read. It reads under the options dec carries,
// except the caller's unmarshal hooks, which it does not apply. Members that
// match no field are kept in Extras.
func (rs *ResultSet) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var f resultSetFields
	if err := jsonv2.UnmarshalDecode(dec, &f, noCallerUnmarshalers); err != nil {
		return err
	}
	*rs = ResultSet(f)
	return nil
}

// UnmarshalJSON decodes the result set as v1 encoding/json reads it:
// member names match case-insensitively. Members that match no field are
// kept in Extras.
func (rs *ResultSet) UnmarshalJSON(data []byte) error {
	return jsonv2.Unmarshal(data, rs, json.DefaultOptionsV1())
}

// UnmarshalJSONFrom decodes the metadata from dec in one pass and replaces
// the receiver with what it read. It reads under the options dec carries,
// except the caller's unmarshal hooks, which it does not apply. Members that
// match no field are kept in Extras.
func (m *ResultMeta) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var f resultMetaFields
	if err := jsonv2.UnmarshalDecode(dec, &f, noCallerUnmarshalers); err != nil {
		return err
	}
	*m = ResultMeta(f)
	return nil
}

// UnmarshalJSON decodes the metadata as v1 encoding/json reads it: member
// names match case-insensitively. Members that match no field are kept in
// Extras.
func (m *ResultMeta) UnmarshalJSON(data []byte) error {
	return jsonv2.Unmarshal(data, m, json.DefaultOptionsV1())
}
