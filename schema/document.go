// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package schema provides editable Draft 2020-12 documents. References remain
// links, including recursive references. Preserve cycles using Ref, not Go pointers.
package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/woozymasta/schemadoc/internal/pointer"
	"github.com/woozymasta/schemadoc/internal/schemacodec"
)

// keywords maps exact, case-sensitive JSON names to fields.
// Standard Go struct decoding would also match extensions differing only in case.
var keywords = func() map[string]int {
	t := reflect.TypeFor[Document]()
	fields := make(map[string]int)

	for i := range t.NumField() {
		if name := t.Field(i).Tag.Get("json"); name != "" && name != "-" {
			fields[name] = i
		}
	}

	return fields
}()

// Document represents a schema or subschema. Its zero value is an empty object.
// Default and Const use raw JSON to distinguish a missing keyword from explicit null.
//
//nolint:tagliatelle // Draft 2020-12 keyword spelling is fixed by the schema dialect.
type Document struct {
	// Boolean is non-nil for the true and false schemas.
	Boolean *bool `json:"-"`

	// Extra preserves unmodeled keywords, including extensions.
	Extra map[string]json.RawMessage `json:"-"`

	// empty records empty string keywords for round trips.
	empty map[string]bool

	// Defs lists definitions owned by this resource.
	Defs map[string]*Document `json:"$defs"`

	// Properties lists named object fields.
	Properties map[string]*Document `json:"properties"`

	// PatternProperties maps regular expressions to matching property schemas.
	PatternProperties map[string]*Document `json:"patternProperties"`

	// AdditionalProperties constrains keys unmatched by Properties or PatternProperties.
	AdditionalProperties *Document `json:"additionalProperties"`

	// Items constrains array elements after the positional PrefixItems schemas.
	Items *Document `json:"items"`

	// Not stores the negated constraint.
	Not *Document `json:"not"`

	// Minimum stores the inclusive lower bound.
	Minimum *json.Number `json:"minimum"`

	// Maximum stores the inclusive upper bound.
	Maximum *json.Number `json:"maximum"`

	// ExclusiveMinimum stores the strict lower bound.
	ExclusiveMinimum *json.Number `json:"exclusiveMinimum"`

	// ExclusiveMaximum stores the strict upper bound.
	ExclusiveMaximum *json.Number `json:"exclusiveMaximum"`

	// MultipleOf stores the numeric step.
	MultipleOf *json.Number `json:"multipleOf"`

	// MinItems stores the minimum array length.
	MinItems *uint64 `json:"minItems"`

	// MaxItems stores the maximum array length.
	MaxItems *uint64 `json:"maxItems"`

	// MinLength stores the minimum string length.
	MinLength *uint64 `json:"minLength"`

	// MaxLength stores the maximum string length.
	MaxLength *uint64 `json:"maxLength"`

	// UniqueItems indicates whether array elements must be unique.
	UniqueItems *bool `json:"uniqueItems"`

	// Dialect stores the schema dialect URI.
	Dialect string `json:"$schema"`

	// ID stores the resource identifier.
	ID string `json:"$id"`

	// Ref identifies a referenced schema without expanding recursive links.
	Ref string `json:"$ref"`

	// Type stores the single JSON type. Leave it empty when using Types.
	Type string `json:"type"`

	// Title stores the short display name.
	Title string `json:"title"`

	// Description stores the human-readable documentation.
	Description string `json:"description"`

	// Format stores the semantic string format.
	Format string `json:"format"`

	// Pattern stores the regular expression constraint.
	Pattern string `json:"pattern"`

	// Types lists alternatives in the array form of the type keyword.
	Types []string `json:"-"`

	// Required lists required property names.
	Required []string `json:"required"`

	// PrefixItems lists positional tuple entries.
	PrefixItems []*Document `json:"prefixItems"`

	// AllOf lists constraints that must all hold.
	AllOf []*Document `json:"allOf"`

	// AnyOf requires at least one matching branch.
	AnyOf []*Document `json:"anyOf"`

	// OneOf requires exactly one matching branch.
	OneOf []*Document `json:"oneOf"`

	// Default is the suggested value. A nil slice omits the annotation.
	Default json.RawMessage `json:"default"`

	// Const stores the only permitted instance.
	Const json.RawMessage `json:"const"`

	// Examples lists sample instances.
	Examples []json.RawMessage `json:"examples"`

	// Enum lists allowed instances.
	Enum []json.RawMessage `json:"enum"`
}

// Parse decodes a JSON schema without fetching external resources.
func Parse(data []byte) (*Document, error) {
	var doc Document

	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	return &doc, nil
}

// ParseYAML decodes a single YAML schema using the CLI's numeric rules.
func ParseYAML(data []byte) (*Document, error) {
	value, err := schemacodec.DecodeYAML(data)
	if err != nil {
		return nil, err
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	return Parse(raw)
}

// UnmarshalJSON replaces the receiver only after successful decoding.
func (d *Document) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("true")) || bytes.Equal(data, []byte("false")) {
		value := data[0] == 't'
		*d = Document{Boolean: &value}

		return nil
	}

	var raw map[string]json.RawMessage

	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	if raw == nil {
		return errors.New("schema must be an object or boolean")
	}

	var doc Document

	fields := reflect.ValueOf(&doc).Elem()

	for key, value := range raw {
		i, known := keywords[key]
		if !known {
			continue
		}

		field := fields.Field(i)
		if key == "type" && value[0] == '[' {
			field = reflect.ValueOf(&doc.Types).Elem()
		}

		if string(value) == "null" && key != "default" && key != "const" {
			return fmt.Errorf("invalid null schema keyword %q", key)
		}

		if err := json.Unmarshal(value, field.Addr().Interface()); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}

		if field.Kind() == reflect.String && field.IsZero() {
			if doc.empty == nil {
				doc.empty = make(map[string]bool)
			}

			doc.empty[key] = true
		}

		delete(raw, key)
	}

	if len(raw) > 0 {
		doc.Extra = raw
	}

	*d = doc

	return nil
}

// MarshalJSON preserves arbitrary-precision literals and unknown keywords.
//
//nolint:gocritic // A value receiver preserves custom encoding for values in interfaces and maps.
func (d Document) MarshalJSON() ([]byte, error) {
	value, err := d.jsonValue(make(map[*Document]bool))
	if err != nil {
		return nil, err
	}

	return json.Marshal(value)
}

// YAML encodes the document with the same precision as its JSON representation.
func (d *Document) YAML() ([]byte, error) {
	data, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}

	node, err := schemacodec.DecodeJSON(data)
	if err != nil {
		return nil, err
	}

	return schemacodec.EncodeYAML(node)
}

// Property finds a direct property, following local definition links on the root.
// It returns the actual field node. Compositions are not flattened.
func (d *Document) Property(name string) (*Document, bool) {
	seen := make(map[*Document]bool)

	for current := d; current != nil && !seen[current]; {
		seen[current] = true
		if field := current.Properties[name]; field != nil {
			return field, true
		}

		parts, err := pointer.Fragment(current.Ref)
		if err != nil || len(parts) != 2 || parts[0] != "$defs" {
			break
		}

		current = d.Defs[parts[1]]
	}

	return nil, false
}

// jsonValue builds the keyword tree once.
// The active path rejects accidental Go cycles
// but allows a caller to share a subschema between siblings.
func (d *Document) jsonValue(active map[*Document]bool) (any, error) {
	if d == nil {
		return nil, errors.New("nil subschema")
	}

	if active[d] {
		return nil, errors.New("cyclic document pointers: use a schema reference")
	}

	active[d] = true
	defer delete(active, d)

	out := make(map[string]any, len(d.Extra))

	for key, value := range d.Extra {
		if _, known := keywords[key]; known {
			return nil, fmt.Errorf("use the typed field for %q", key)
		}

		out[key] = value
	}

	fields := reflect.ValueOf(d).Elem()

	for key, i := range keywords {
		field := fields.Field(i)
		if field.IsZero() && !d.empty[key] {
			continue
		}

		value, err := keywordValue(field.Interface(), active)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}

		out[key] = value
	}

	if d.Types != nil {
		if d.Type != "" {
			return nil, errors.New("schema cannot set both Type and Types")
		}

		out["type"] = d.Types
	}

	if d.Boolean != nil {
		if len(out) > 0 {
			return nil, errors.New("boolean schema cannot have keywords")
		}

		return *d.Boolean, nil
	}

	return out, nil
}

// keywordValue unwraps nested schema containers while leaving instance data intact.
func keywordValue(value any, active map[*Document]bool) (any, error) {
	switch node := value.(type) {
	case *Document:
		return node.jsonValue(active)

	case map[string]*Document:
		result := make(map[string]any, len(node))
		for name, child := range node {
			item, err := child.jsonValue(active)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}

			result[name] = item
		}

		return result, nil

	case []*Document:
		result := make([]any, len(node))
		for i, child := range node {
			item, err := child.jsonValue(active)
			if err != nil {
				return nil, fmt.Errorf("%d: %w", i, err)
			}

			result[i] = item
		}

		return result, nil

	default:
		return value, nil
	}
}
