// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package constraints

import (
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"

	js "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/woozymasta/schemadoc/internal/pointer"
)

// Rule identifies a constraint and its original location, including through references.
type Rule struct {
	// Keyword names the constraint.
	Keyword Keyword

	// SchemaPath is a local JSON Pointer fragment.
	SchemaPath string

	// Value is the exact JSON keyword value.
	Value json.RawMessage
}

// Field describes a declared location. Rules at the same path apply together.
type Field struct {
	// Path uses $ for the root, [] for array elements and .* for map values.
	Path string

	// Parent is the enclosing field pattern, or the empty string at the root.
	Parent string

	// Rules keeps independent constraints from allOf and reference siblings.
	Rules []Rule

	// Required reports unconditional presence in the enclosing object.
	Required bool

	// Recursive marks a reference back to an ancestor. Traversal stops at that edge.
	Recursive bool
}

// Fields visits the root and its declared descendants in deterministic order.
//
// Alternative and conditional branches remain rules on their owning field.
// Instances matched only by patternProperties are not enumerated.
func (v *Validator) Fields() iter.Seq[Field] {
	return func(yield func(Field) bool) {
		v.walk(Field{Path: "$"}, []*js.Schema{v.root}, make(map[*js.Schema]bool), yield)
	}
}

// Lookup finds a field by its exact pattern, for example $.Objects[].pos.
func (v *Validator) Lookup(pattern string) (Field, bool) {
	for field := range v.Fields() {
		if field.Path == pattern {
			return field, true
		}
	}

	return Field{}, false
}

// Index returns a caller-owned snapshot keyed by field pattern.
//
// A nil filter selects all fields.
// Otherwise it keeps fields with a matching rule and their ancestors.
// All rules on retained fields remain available.
func (v *Validator) Index(filter Filter) map[string]Field {
	all := make(map[string]Field)
	selected := make(map[string]Field)

	for field := range v.Fields() {
		all[field.Path] = field
		if filter == nil || !slices.ContainsFunc(field.Rules, func(r Rule) bool { return filter(r.Keyword) }) {
			continue
		}

		// Parents are visited before their children, including quoted property names.
		for path := field.Path; path != ""; path = all[path].Parent {
			if _, ok := selected[path]; ok {
				break
			}

			selected[path] = all[path]
		}
	}

	if filter == nil {
		return all
	}

	return selected
}

// Literal returns the JSON text of a unique keyword, or an empty string if absent or repeated.
// Inspect Rules to distinguish multiple constraints.
func (f Field) Literal(keyword Keyword) string {
	var value string

	for _, rule := range f.Rules {
		if rule.Keyword != keyword {
			continue
		}

		if value != "" {
			return ""
		}

		value = string(rule.Value)
	}

	return value
}

// walk merges siblings before descending
// so a property declared in several conjuncts has a single path
// Recursion detection stays local to this branch.
func (v *Validator) walk(
	field Field,
	nodes []*js.Schema,
	active map[*js.Schema]bool,
	yield func(Field) bool,
) bool {
	children := make(map[string][]*js.Schema)
	mandatory := make(map[string]bool)
	seen := make(map[*js.Schema]bool)

	for len(nodes) > 0 {
		s := nodes[0]
		nodes = nodes[1:]

		if seen[s] {
			continue
		}

		seen[s] = true
		if s.Ref != nil {
			nodes = append(nodes, s.Ref)
			if s.DraftVersion < 2019 {
				continue
			}
		}

		nodes = append(nodes, s.AllOf...)
		field.Rules = append(field.Rules, v.rules(s)...)

		if active[s] {
			field.Recursive = true

			continue
		}

		for _, name := range s.Required {
			mandatory[propertySuffix(name)] = true
		}

		for name, sub := range s.Properties {
			key := propertySuffix(name)
			children[key] = append(children[key], sub)
		}

		if sub, ok := s.AdditionalProperties.(*js.Schema); ok {
			children[".*"] = append(children[".*"], sub)
		}

		if s.Items2020 != nil {
			children["[]"] = append(children["[]"], s.Items2020)
		}

		prefix := s.PrefixItems
		switch items := s.Items.(type) {
		case *js.Schema:
			children["[]"] = append(children["[]"], items)

		case []*js.Schema:
			prefix = items
		}

		for i, item := range prefix {
			key := fmt.Sprintf("[%d]", i)
			children[key] = append(children[key], item)
		}
	}

	if !yield(field) {
		return false
	}

	if len(children) == 0 {
		return true
	}

	next := maps.Clone(active)
	maps.Copy(next, seen)

	for _, key := range slices.Sorted(maps.Keys(children)) {
		child := Field{
			Path:     field.Path + key,
			Parent:   field.Path,
			Required: mandatory[key],
		}
		if !v.walk(child, children[key], next, yield) {
			return false
		}
	}

	return true
}

// rules reads original literals without converting bounds through floating point.
func (v *Validator) rules(s *js.Schema) []Rule {
	_, fragment, _ := strings.Cut(s.Location, "#")

	parts, err := pointer.Fragment("#" + fragment)
	if err != nil {
		return nil
	}

	_, value := locate(v.raw, parts)
	if value == false {
		return []Rule{
			{
				Keyword:    "false",
				SchemaPath: pointer.Reference(parts...),
				Value:      json.RawMessage("false"),
			},
		}
	}

	obj, _ := value.(map[string]any)

	var rules []Rule

	for _, key := range slices.Sorted(maps.Keys(obj)) {
		switch Keyword(key) {
		case
			Type,
			Enum,
			Minimum, Maximum,
			MinItems, MaxItems,
			MinLength, MaxLength,
			Required,
			AdditionalProperties,
			"minProperties", "maxProperties",
			"multipleOf",
			"exclusiveMinimum", "exclusiveMaximum",
			"uniqueItems",
			"const",
			"pattern",
			"format",
			"anyOf", "oneOf", "not",
			"if", "then", "else",
			"contains",
			"minContains", "maxContains",
			"propertyNames", "patternProperties",
			"dependentRequired", "dependentSchemas",
			"unevaluatedItems", "unevaluatedProperties":
			location, raw := v.literal(s.Location, key)
			rules = append(rules, Rule{
				Keyword:    Keyword(key),
				SchemaPath: location,
				Value:      raw,
			})
		}
	}

	return rules
}
