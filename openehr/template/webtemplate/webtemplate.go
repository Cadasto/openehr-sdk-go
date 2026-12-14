package webtemplate

import (
	"encoding/json"
	"errors"

	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// defaultVersion is the EHRbase openEHR_SDK WebTemplate schema version
// this package mirrors (REQ-106, ADR-0014).
const defaultVersion = "2.3"

// WebTemplate is the root of the exported document. A WebTemplate is
// read-only once made, by [Build] or by a caller who decodes or assembles
// one: its nodes may share maps and slices, and the FLAT and STRUCTURED
// codecs keep what they derive from it, so a caller that needs a different
// tree makes a new one, for a built tree by changing the template and
// building again. The codecs hold its nodes for as long as it lives, so a
// WebTemplate that shares one struct value with one of its own nodes is never
// freed once a codec has read it; [Build], decoding, and nodes made with
// &Node{...} never put them together.
type WebTemplate struct {
	TemplateID      string   `json:"templateId"`
	Version         string   `json:"version"`
	DefaultLanguage string   `json:"defaultLanguage"`
	Languages       []string `json:"languages"`
	Tree            *Node    `json:"tree"`
}

// Node is one element of the WebTemplate tree. A max of -1
// denotes an unbounded upper occurrence.
type Node struct {
	ID                    string            `json:"id"`
	Name                  string            `json:"name,omitempty"`
	LocalizedName         string            `json:"localizedName,omitempty"`
	RMType                string            `json:"rmType"`
	NodeID                string            `json:"nodeId,omitempty"`
	Min                   int               `json:"min"`
	Max                   int               `json:"max"`
	LocalizedNames        map[string]string `json:"localizedNames,omitempty"`
	LocalizedDescriptions map[string]string `json:"localizedDescriptions,omitempty"`
	AQLPath               string            `json:"aqlPath"`
	Inputs                []Input           `json:"inputs,omitempty"`
	Children              []*Node           `json:"children,omitempty"`
}

// Input is one logical form input under a leaf Node.
type Input struct {
	Suffix      string          `json:"suffix,omitempty"`
	Type        string          `json:"type"`
	List        []InputListItem `json:"list,omitempty"`
	ListOpen    bool            `json:"listOpen,omitempty"`
	Validation  *Validation     `json:"validation,omitempty"`
	Terminology string          `json:"terminology,omitempty"`
}

// InputListItem is one entry of a coded or ordinal input's list.
type InputListItem struct {
	Value           string            `json:"value"`
	Label           string            `json:"label,omitempty"`
	Ordinal         *int              `json:"ordinal,omitempty"`
	LocalizedLabels map[string]string `json:"localizedLabels,omitempty"`
	// CurrentStates lists, on an entry of an ACTION's careflow_step input,
	// the codes of the openEHR instruction states the template lets that
	// careflow step reach: the current_state codes its ISM transition admits.
	CurrentStates []string `json:"currentStates,omitempty"`
}

// Validation carries a numeric or temporal constraint on an input.
type Validation struct {
	Range     *Range `json:"range,omitempty"`
	Precision *Range `json:"precision,omitempty"`
	Pattern   string `json:"pattern,omitempty"`
}

// Range is a numeric interval with optional inclusive/exclusive operators.
type Range struct {
	Min   *float64 `json:"min,omitempty"`
	MinOp string   `json:"minOp,omitempty"`
	Max   *float64 `json:"max,omitempty"`
	MaxOp string   `json:"maxOp,omitempty"`
}

type config struct {
	compiled        *templatecompile.Compiled
	defaultLanguage string
	languages       []string
}

// Option customises Build and Marshal. No options are defined yet:
// the languages are the ones the compiled template is written in, each
// labelled with the terms the template gives in it, and the version is
// fixed to the schema this package implements. The type exists so
// future overrides can be added without a signature break.
type Option func(*config)

// ErrEmptyTemplate is returned when the compiled template has no root.
var ErrEmptyTemplate = errors.New("webtemplate: compiled template has no root")

// ErrNoDefaultLanguage is returned when the compiled template carries no
// resolvable default language. Build never emits "defaultLanguage": "".
var ErrNoDefaultLanguage = errors.New("webtemplate: compiled template has no default language")

// ErrIDCollision is returned when two sibling nodes still share an id
// after disambiguation. The pinned template-level name and the next
// free numeric suffix make that unreachable from template input, so it
// signals a builder bug. Build fails rather than emit duplicate
// ids, because ids must be unique for FLAT paths to be unambiguous.
var ErrIDCollision = errors.New("webtemplate: duplicate sibling id")

// Marshal builds and JSON-encodes the WebTemplate.
func Marshal(c *templatecompile.Compiled, opts ...Option) ([]byte, error) {
	wt, err := Build(c, opts...)
	if err != nil {
		return nil, err
	}
	return json.Marshal(wt)
}
