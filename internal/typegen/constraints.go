// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/internal/pointer"
)

// inheritedBounds are scalar Go limits shared by a definition and its overlays.
var inheritedBounds = []string{"minimum", "maximum", "minItems", "maxItems"}

// constraint holds a parsed tag before it is applied to a schema.
type constraint struct {
	key  string // Canonical item path and keyword.
	text string // Literal before type conversion.
}

// constraints normalizes both tag grammars before any keyword mutates the field.
func constraints(tags []string, node schema, mode goschema.TagMode) ([]constraint, error) {
	out := make([]constraint, 0, len(tags))
	seen := make(map[string]bool)
	scalarDefault := false

	for _, raw := range tags {
		key, text, ok := strings.Cut(raw, "=")
		key = strings.TrimSpace(key)

		if !ok {
			switch key {
			case "required", "nullable", "uniqueItems", "readOnly", "writeOnly", "deprecated", "additionalProperties":
				text = "true"

			default:
				return nil, fmt.Errorf("%s requires a value", key)
			}
		}

		if node["type"] == "array" && mode == goschema.TagsCompact {
			switch key {
			case "minLength",
				"maxLength",
				"pattern",
				"format",
				"minimum",
				"maximum",
				"exclusiveMinimum",
				"exclusiveMaximum",
				"multipleOf",
				"minProperties",
				"maxProperties":
				key = "items." + key
			}
		}

		keyword := key[strings.LastIndex(key, ".")+1:]
		repeatDefault := key == "default" &&
			mode == goschema.TagsCompact &&
			node["type"] == "array" &&
			!strings.HasPrefix(strings.TrimSpace(text), "[")

		if seen[key] &&
			keyword != "enum" &&
			keyword != "example" &&
			(!scalarDefault || !repeatDefault) {
			return nil, fmt.Errorf("duplicate %s", key)
		}

		if key == "default" {
			scalarDefault = repeatDefault
		}

		seen[key] = true
		if (keyword == "example" && seen[key+"s"]) ||
			(keyword == "examples" && seen[strings.TrimSuffix(key, "s")]) {
			return nil, errors.New("cannot combine example and examples")
		}

		out = append(out, constraint{key: key, text: text})
	}

	// Presence and type decisions must precede conversion of typed literals.
	slices.SortStableFunc(out, func(a, b constraint) int {
		rank := func(k string) int {
			switch k {
			case "type":
				return 0

			case "nullable":
				return 1

			default:
				return 2
			}
		}

		return rank(a.key) - rank(b.key)
	})

	return out, nil
}

// exposeShape borrows the type, bounds and item information needed to interpret field constraints.
// Keep $ref siblings local to the field, never to its definition.
func exposeShape(node schema, defs map[string]schema, active map[string]bool) func() {
	ref, _ := node["$ref"].(string)
	if ref == "" {
		if item, ok := node["items"].(schema); ok {
			return exposeShape(item, defs, active)
		}

		return func() {}
	}

	parts, err := pointer.Fragment(ref)
	if err != nil || len(parts) != 2 || parts[0] != "$defs" || active[ref] {
		return func() {}
	}

	base := defs[parts[1]]
	if base == nil {
		return func() {}
	}

	active[ref] = true

	return borrowShape(node, base, defs, active)
}

// borrowShape creates a fresh overlay at every array depth.
func borrowShape(dst, src schema, defs map[string]schema, active map[string]bool) func() {
	if ref, ok := src["$ref"].(string); ok {
		previous, existed := dst["$ref"]
		dst["$ref"] = ref
		clean := exposeShape(dst, defs, active)

		return func() {
			clean()

			if existed {
				dst["$ref"] = previous
			} else {
				delete(dst, "$ref")
			}
		}
	}

	dst["type"] = src["type"]
	for _, key := range inheritedBounds {
		if bound, ok := src[key]; ok {
			dst[key] = bound
		}
	}

	var (
		item  schema
		clean func()
	)

	if inner, ok := src["items"].(schema); ok {
		item = schema{}
		dst["items"] = item
		clean = borrowShape(item, inner, defs, active)
	}

	return func() {
		delete(dst, "type")

		for _, key := range inheritedBounds {
			if bound, ok := src[key]; ok && dst[key] == bound {
				delete(dst, key)
			}
		}

		if clean != nil {
			clean()

			if len(item) == 0 {
				delete(dst, "items")
			}
		}
	}
}

// addGroup collects fields with the same title into one required alternative.
func addGroup(p *property, key, title string) error {
	if title == "" || p.parent == nil {
		return fmt.Errorf("%s requires a group name", key)
	}

	kind := "oneOf"
	if key == "anyof_required" {
		kind = "anyOf"
	}

	groups, _ := p.parent[kind].([]schema)
	for _, group := range groups {
		if group["title"] == title {
			group["required"] = append(group["required"].([]string), p.name)

			return nil
		}
	}

	p.parent[kind] = append(groups, schema{
		"title":    title,
		"required": []string{p.name},
	})

	return nil
}

// separateTags reads actual keys, including invalid item paths on scalar fields.
func separateTags(tag reflect.StructTag) []string {
	var out []string

	raw := strings.TrimSpace(string(tag))

	for raw != "" {
		key, rest, ok := strings.Cut(raw, ":")
		if !ok {
			break
		}

		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			break
		}

		raw = strings.TrimSpace(rest[len(quoted):])
		word := key

		for strings.HasPrefix(word, "items.") {
			word = strings.TrimPrefix(word, "items.")
		}

		if slices.Contains(separateKeys, word) {
			text, _ := strconv.Unquote(quoted)
			out = append(out, key+"="+text)
		}
	}

	return out
}

// setAlternatives restricts dynamic values without overriding a concrete Go representation.
func setAlternatives(dst schema, key, text string) error {
	keyword := "oneOf"
	if strings.HasPrefix(key, "anyof_") {
		keyword = "anyOf"
	}

	refs := strings.HasSuffix(key, "_ref")
	if refs && dst["type"] == "array" {
		items, ok := dst["items"].(schema)
		if !ok {
			return errors.New("missing item schema")
		}

		dst = items
	}

	if dst["type"] != nil || dst["$ref"] != nil {
		return errors.New("use a dynamic Go type for alternatives")
	}

	if dst[keyword] != nil {
		return fmt.Errorf("conflicting %s alternatives", keyword)
	}

	var branches []schema

	for raw := range strings.SplitSeq(text, ";") {
		part := strings.TrimSpace(raw)
		if refs {
			if _, err := pointer.Fragment(part); err != nil {
				return err
			}

			branches = append(branches, schema{"$ref": part})
		} else {
			branch := schema{}
			if err := setKeyword(branch, "type", part, goschema.TagsCompact); err != nil {
				return err
			}

			branches = append(branches, branch)
		}
	}

	dst[keyword] = branches

	return nil
}
