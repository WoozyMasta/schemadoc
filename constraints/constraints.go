// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package constraints compiles JSON Schema documents for repeated instance
// validation. It does not load external files or fetch remote schemas.
package constraints

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	js "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"github.com/woozymasta/schemadoc/internal/pointer"
)

const (
	// Minimum selects an inclusive numeric lower bound.
	Minimum Keyword = "minimum"
	// Maximum selects an inclusive numeric upper bound.
	Maximum Keyword = "maximum"
	// MinItems selects minimum array lengths.
	MinItems Keyword = "minItems"
	// MaxItems selects maximum array lengths.
	MaxItems Keyword = "maxItems"
	// MinLength selects minimum string lengths.
	MinLength Keyword = "minLength"
	// MaxLength selects maximum string lengths.
	MaxLength Keyword = "maxLength"
	// Enum selects allowed-value checks.
	Enum Keyword = "enum"
	// Required selects missing property checks.
	Required Keyword = "required"
	// AdditionalProperties selects unexpected property checks.
	AdditionalProperties Keyword = "additionalProperties"
	// Type selects instance type checks.
	Type Keyword = "type"
)

// Keyword is a JSON Schema keyword, including those without dedicated constants.
type Keyword string

// Filter selects reported violations after full validation.
type Filter func(Keyword) bool

// Validator is safe to reuse concurrently after Compile.
type Validator struct {
	raw  any        // Original numeric literals and keyword values.
	root *js.Schema // Compiled root with resolved links.
}

// Violation describes one failed assertion. Paths refer to the unmodified input.
type Violation struct {
	// Keyword identifies the failed assertion. False schemas use "false".
	Keyword Keyword

	// SchemaPath is a dereferenced JSON Pointer fragment in the schema.
	SchemaPath string

	// InstancePath locates the offending instance or the containing object.
	InstancePath Path

	// Expected holds the keyword literal, preserving numeric precision.
	Expected json.RawMessage

	// Actual holds the scalar instance. Containers are omitted.
	Actual json.RawMessage

	// Names lists missing or unexpected properties for object-wide failures.
	Names []string

	// Causes preserves conditional and alternative failures under their parent.
	Causes []Violation

	// Size counts array elements, object properties or Unicode code points for strings.
	Size int
}

// Compile checks a schema once. An invalid schema is an error, not a violation.
func Compile(data []byte) (*Validator, error) {
	raw, err := js.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode schema: %w", err)
	}

	const resource = "urn:schemadoc:constraints"

	c := js.NewCompiler()
	c.UseLoader(js.SchemeURLLoader{})

	if err := c.AddResource(resource, raw); err != nil {
		return nil, fmt.Errorf("register schema: %w", err)
	}

	root, err := c.Compile(resource)
	if err != nil {
		return nil, fmt.Errorf("compile schema: %w", err)
	}

	return &Validator{root: root, raw: raw}, nil
}

// Only matches any listed keyword. With no keywords it matches nothing.
func Only(keys ...Keyword) Filter {
	allowed := slices.Clone(keys)

	return func(k Keyword) bool { return slices.Contains(allowed, k) }
}

// ValidateJSON returns ordered findings for one JSON value.
//
// Malformed input returns an error.
// Filters intersect and apply only to top-level findings.
// An empty filtered result does not imply full schema validity.
func (v *Validator) ValidateJSON(data []byte, filters ...Filter) ([]Violation, error) {
	instance, err := js.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode instance: %w", err)
	}

	return v.validate(instance, filters, true)
}

// Validate checks an already decoded JSON tree without a serialization pass.
//
// Use map[string]any, []any, nil, bool, string, finite floats, integers or json.Number.
// Represent null with nil. A typed nil map or slice denotes an empty container.
// Unsupported values return an error even in ignored fields.
//
// The caller must not modify the instance during validation.
func (v *Validator) Validate(instance any, filters ...Filter) ([]Violation, error) {
	return v.validate(instance, filters, false)
}

// validate shares filtering and ordering across both input forms.
func (v *Validator) validate(instance any, filters []Filter, decoded bool) ([]Violation, error) {
	if err := checkInstance(instance, 0, decoded); err != nil {
		return nil, fmt.Errorf("invalid JSON instance: %w", err)
	}

	err := v.root.Validate(instance)
	if err == nil {
		return nil, nil
	}

	var failure *js.ValidationError

	if !errors.As(err, &failure) {
		return nil, err
	}

	out := v.findings(instance, []*js.ValidationError{failure})

	for _, filter := range filters {
		if filter != nil {
			out = slices.DeleteFunc(out, func(f Violation) bool { return !filter(f.Keyword) })
		}
	}

	return out, nil
}

// findings unwraps structural context.
// A failed alternative is not an independent assertion, so its branch diagnostics remain nested.
func (v *Validator) findings(instance any, failures []*js.ValidationError) []Violation {
	var out []Violation

	for _, failure := range failures {
		nested := v.findings(instance, failure.Causes)
		keys := failure.ErrorKind.KeywordPath()

		var names []string

		switch k := failure.ErrorKind.(type) {
		case *kind.Schema, *kind.Group, *kind.Reference, *kind.AllOf:
			if len(nested) > 0 {
				out = append(out, nested...)

				continue
			}

		case *kind.Required:
			names = slices.Clone(k.Missing)

		case *kind.AdditionalProperties:
			names = slices.Clone(k.Properties)

		case *kind.Not:
			keys = []string{"not"}
		}

		slices.Sort(names)

		keyword := Keyword("false")
		if len(keys) > 0 {
			keyword = Keyword(keys[0])
		} else if _, ok := failure.ErrorKind.(*kind.FalseSchema); !ok {
			keyword = "schema"
		}

		path, actual := locate(instance, failure.InstanceLocation)
		location, expected := v.literal(failure.SchemaURL, keys...)
		item := Violation{
			Keyword:      keyword,
			InstancePath: path,
			SchemaPath:   location,
			Expected:     expected,
			Names:        names,
			Causes:       nested,
		}

		switch value := actual.(type) {
		case []any:
			item.Size = len(value)

		case map[string]any:
			item.Size = len(value)

		default:
			if str, ok := actual.(string); ok {
				item.Size = utf8.RuneCountInString(str)
			}

			item.Actual, _ = json.Marshal(actual)
		}

		out = append(out, item)
	}

	slices.SortFunc(out, func(a, b Violation) int {
		if c := comparePaths(a.InstancePath, b.InstancePath); c != 0 {
			return c
		}

		return strings.Compare(a.SchemaPath, b.SchemaPath)
	})

	return out
}

// literal resolves a compiled location in the original document, never a float64 copy.
func (v *Validator) literal(location string, keys ...string) (string, json.RawMessage) {
	_, fragment, _ := strings.Cut(location, "#")

	tokens, err := pointer.Fragment("#" + fragment)
	if err != nil {
		return location, nil
	}

	tokens = append(tokens, keys...)
	_, value := locate(v.raw, tokens)
	raw, _ := json.Marshal(value)

	return pointer.Reference(tokens...), raw
}
