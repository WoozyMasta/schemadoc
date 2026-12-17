// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/types"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/woozymasta/schemadoc/goschema"
)

// separateKeys enumerates supported tags without interpreting unrelated application metadata.
var separateKeys = []string{
	"title",
	"contentEncoding",
	"contentMediaType",
	"description",
	"format",
	"pattern",
	"minimum",
	"maximum",
	"exclusiveMinimum",
	"exclusiveMaximum",
	"multipleOf",
	"minLength",
	"maxLength",
	"minItems",
	"maxItems",
	"minProperties",
	"maxProperties",
	"uniqueItems",
	"required",
	"readOnly",
	"writeOnly",
	"deprecated",
	"enum",
	"default",
	"const",
	"example",
	"examples",
	"nullable",
	"oneof_required",
	"oneof_ref",
	"oneof_type",
	"anyof_ref",
	"anyof_type",
	"anchor",
	"anyof_required",
	"additionalProperties",
}

// applyTags combines one explicit tag grammar with the field's JSON wire options.
func applyTags(value schema, p *property, mode goschema.TagMode) error {
	var fallback any

	if _, flags, ok := strings.Cut(p.tag.Get("json"), ","); ok &&
		slices.Contains(strings.Split(flags, ","), "string") {
		quotedScalar(value)

		fallback = value["examples"]
		delete(value, "examples")
	}

	raw := p.tag.Get("jsonschema")

	var tags []string

	switch mode {
	case goschema.TagsDescription:
		if raw != "" {
			value["description"] = raw
		}

	case goschema.TagsSeparate:
		tags = separateTags(p.tag)

	case goschema.TagsCompact:
		tags = compactTags(raw)
	}

	if text, ok := p.tag.Lookup("jsonschema_description"); ok {
		value["description"] = text
	}

	clean := exposeShape(value, p.defs, make(map[string]bool))

	parsed, err := constraints(tags, value, mode)
	if err != nil {
		return err
	}

	nullable := p.nullable

	for _, entry := range parsed {
		key, text := entry.key, entry.text
		p.keyword = key

		if key == "oneof_required" || key == "anyof_required" {
			if err := addGroup(p, key, text); err != nil {
				return err
			}

			continue
		}

		dst := value
		keyword := key

		for strings.HasPrefix(keyword, "items.") {
			dst, _ = dst["items"].(schema)
			if dst == nil {
				return fmt.Errorf("%s requires an array", key)
			}

			keyword = strings.TrimPrefix(keyword, "items.")
		}

		if nullable && text == "null" && (key == "default" || key == "const" || key == "example") {
			if key == "example" {
				samples, _ := dst["examples"].([]any)
				dst["examples"] = append(samples, nil)
			} else {
				dst[key] = nil
			}

			continue
		}

		if key == "required" || key == "nullable" {
			if text != "true" && text != "false" {
				return fmt.Errorf("%s expects true or false", key)
			}

			if key == "required" {
				p.optional = text != "true"
			} else {
				nullable = text == "true"
			}

			continue
		}

		// Duration literals are convenient in Go tags, but JSON carries nanoseconds.
		if (key == "default" || key == "example" || key == "const" || key == "enum") &&
			p.field != nil &&
			isDuration(p.field.Type()) {
			if duration, err := time.ParseDuration(text); err == nil {
				text = strconv.FormatInt(int64(duration), 10)
			}
		}

		if err := setKeyword(dst, keyword, text, mode); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}

	for _, tag := range compactTags(p.tag.Get("jsonschema_extras")) {
		key, text, ok := strings.Cut(tag, "=")
		p.keyword = key

		if !ok || !strings.HasPrefix(key, "x-") {
			return fmt.Errorf("invalid schema extra %q", tag)
		}

		if _, ok := value[key]; ok {
			return fmt.Errorf("conflicting schema extra %s", key)
		}

		value[key] = text
	}

	if err := checkBounds(value); err != nil {
		return err
	}

	if fallback != nil &&
		value["examples"] == nil &&
		value["default"] == nil &&
		value["enum"] == nil &&
		value["const"] == nil {
		value["examples"] = fallback
	}

	clean()

	if nullable {
		nonNull := make(schema)

		for key, v := range value {
			switch key {
			case "description", "title", "default", "examples", "deprecated", "readOnly", "writeOnly":
				// Annotations apply to the entire nullable property.

			default:
				nonNull[key] = v
				delete(value, key)
			}
		}

		value["anyOf"] = []schema{
			nonNull,
			{"type": "null"},
		}
	}

	return nil
}

// isDuration recognizes the standard duration type through aliases and pointers.
func isDuration(t types.Type) bool {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}

	named, ok := t.(*types.Named)

	return ok &&
		named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "time" &&
		named.Obj().Name() == "Duration"
}

// compactTags splits legacy key=value lists while preserving escaped commas.
func compactTags(raw string) []string {
	var (
		out  []string
		item strings.Builder
	)

	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '\\' && i+1 < len(raw) && raw[i+1] == ',':
			item.WriteByte(',')

			i++

		case raw[i] == ',':
			if item.Len() > 0 {
				out = append(out, item.String())
				item.Reset()
			}

		default:
			item.WriteByte(raw[i])
		}
	}

	if item.Len() > 0 {
		out = append(out, item.String())
	}

	return out
}

// setKeyword validates values against the destination type before publishing them.
func setKeyword(dst schema, key, text string, mode goschema.TagMode) error {
	kind, _ := dst["type"].(string)

	switch key {
	case "anchor":
		dst["$anchor"] = text

	case "oneof_type", "anyof_type", "oneof_ref", "anyof_ref":
		return setAlternatives(dst, key, text)

	case "title", "description", "format", "pattern", "contentEncoding", "contentMediaType":
		if (key == "pattern" || key == "contentEncoding" || key == "contentMediaType") && kind != "string" {
			return fmt.Errorf("not applicable to %s", kind)
		}

		if key == "pattern" {
			if _, err := regexp.Compile(text); err != nil {
				return err
			}

			// A user pattern must not replace the Go wire grammar.
			if original, ok := dst["pattern"].(string); ok && original != text {
				all, _ := dst["allOf"].([]any)
				dst["allOf"] = append(all, schema{"pattern": original})
			}
		}

		dst[key] = text

	case "type":
		if kind != "" && kind != text {
			return fmt.Errorf("conflicts with Go wire type %s", kind)
		}

		switch text {
		case "integer", "number", "string", "boolean", "object", "array", "null":
			dst[key] = text

		default:
			return fmt.Errorf("unknown JSON type %q", text)
		}

	case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf":
		if kind != "integer" && kind != "number" {
			return fmt.Errorf("not applicable to %s", kind)
		}

		v, err := tagValue("number", text)
		if err != nil {
			return err
		}

		if key == "multipleOf" {
			n, _ := new(big.Rat).SetString(text)
			if n == nil || n.Sign() <= 0 {
				return errors.New("expected a positive number")
			}
		}

		if old, ok := dst[key]; ok && (key == "minimum" || key == "maximum") {
			a, _ := new(big.Rat).SetString(fmt.Sprint(old))
			b, _ := new(big.Rat).SetString(text)

			if a != nil && b != nil && (key == "minimum" && b.Cmp(a) < 0 || key == "maximum" && b.Cmp(a) > 0) {
				return fmt.Errorf("outside Go type range %v", old)
			}
		}

		dst[key] = v

	case "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
		if strings.HasSuffix(key, "Length") && kind != "string" ||
			strings.HasSuffix(key, "Items") && kind != "array" ||
			strings.HasSuffix(key, "Properties") && kind != "object" {
			return fmt.Errorf("not applicable to %s", kind)
		}

		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return err
		}

		if old, ok := dst[key]; ok && fmt.Sprint(old) != text {
			return fmt.Errorf("conflicts with fixed array length %v", old)
		}

		dst[key] = n

	case "uniqueItems", "readOnly", "writeOnly", "deprecated", "additionalProperties":
		if key == "uniqueItems" && kind != "array" || key == "additionalProperties" && kind != "object" {
			return fmt.Errorf("not applicable to %s", kind)
		}

		if text != "true" && text != "false" {
			return errors.New("expected true or false")
		}

		dst[key] = text == "true"

	case "examples", "enum", "example", "default", "const":
		return setLiteral(dst, key, kind, text, mode)

	default:
		return fmt.Errorf("unsupported schema keyword %q (escape literal commas in compact tags)", key)
	}

	return nil
}

// setLiteral supports repeated compact enum/example keys and JSON lists in separate tags.
func setLiteral(dst schema, key, kind, text string, mode goschema.TagMode) error {
	if key == "default" &&
		kind == "array" &&
		mode == goschema.TagsCompact &&
		!strings.HasPrefix(strings.TrimSpace(text), "[") {
		item, _ := dst["items"].(schema)
		itemKind, _ := item["type"].(string)

		v, err := tagValue(itemKind, text)
		if err != nil {
			return err
		}

		prior, _ := dst[key].([]any)
		dst[key] = append(prior, v)

		return nil
	}

	if (key == "example" || key == "enum") && kind == "array" {
		if items, ok := dst["items"].(schema); ok {
			dst = items
			kind, _ = dst["type"].(string)
		}
	}

	if key == "examples" ||
		key == "enum" && mode == goschema.TagsSeparate && strings.HasPrefix(strings.TrimSpace(text), "[") {
		var values []json.RawMessage

		if err := json.Unmarshal([]byte(text), &values); err != nil {
			return err
		}

		if len(values) == 0 {
			return errors.New("expected a non-empty JSON array")
		}

		for i, raw := range values {
			if kind == "string" {
				if raw[0] != '"' {
					return fmt.Errorf("element %d must be a string", i)
				}

				continue
			}

			if _, err := tagValue(kind, string(raw)); err != nil {
				return fmt.Errorf("element %d: %w", i, err)
			}
		}

		dst[key] = values

		return nil
	}

	inputs := []string{text}
	if key == "enum" && mode == goschema.TagsSeparate {
		inputs = strings.Split(text, ",")
	}

	for _, input := range inputs {
		value, err := tagValue(kind, input)
		if err != nil {
			return err
		}

		switch key {
		case "example", "enum":
			if key == "example" {
				key = "examples"
			}

			values, _ := dst[key].([]any)
			dst[key] = append(values, value)

		default:
			dst[key] = value
		}
	}

	return nil
}

// tagValue keeps string identifiers, leading zeroes and exact JSON numbers intact.
func tagValue(kind, text string) (any, error) {
	if kind == "string" {
		return text, nil
	}

	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()

	var v any

	if !json.Valid([]byte(text)) {
		return nil, fmt.Errorf("invalid %s literal %q", kind, text)
	}

	if err := decoder.Decode(&v); err != nil {
		return nil, err
	}

	switch v.(type) {
	case bool:
		if kind == "boolean" {
			return v, nil
		}

	case json.Number:
		if kind == "number" || kind == "integer" && !strings.ContainsAny(text, ".eE") {
			return v, nil
		}

	case []any:
		if kind == "array" {
			return v, nil
		}

	case map[string]any:
		if kind == "object" {
			return v, nil
		}
	}

	if kind == "" {
		return v, nil
	}

	return nil, fmt.Errorf("expected %s, got %q", kind, text)
}

// checkBounds compares exact values so large integers do not collapse into the same float.
func checkBounds(dst schema) error {
	for dst != nil {
		for _, pair := range [][2]string{
			{"minimum", "maximum"},
			{"minimum", "exclusiveMaximum"},
			{"exclusiveMinimum", "maximum"},
			{"exclusiveMinimum", "exclusiveMaximum"},
			{"minLength", "maxLength"},
			{"minItems", "maxItems"},
			{"minProperties", "maxProperties"},
		} {
			if dst[pair[0]] == nil || dst[pair[1]] == nil {
				continue
			}

			lo, _ := new(big.Rat).SetString(fmt.Sprint(dst[pair[0]]))
			hi, _ := new(big.Rat).SetString(fmt.Sprint(dst[pair[1]]))

			exclusive := pair[0] == "exclusiveMinimum" || pair[1] == "exclusiveMaximum"
			if lo == nil || hi == nil || lo.Cmp(hi) > 0 || exclusive && lo.Cmp(hi) == 0 {
				return fmt.Errorf("%s conflicts with %s", pair[0], pair[1])
			}

			if dst["type"] == "integer" {
				first := new(big.Int).Div(lo.Num(), lo.Denom())
				if !lo.IsInt() || pair[0] == "exclusiveMinimum" {
					first.Add(first, big.NewInt(1))
				}

				cmp := new(big.Rat).SetInt(first).Cmp(hi)
				if cmp > 0 || cmp == 0 && pair[1] == "exclusiveMaximum" {
					return fmt.Errorf("no integer between %s and %s", pair[0], pair[1])
				}
			}
		}

		dst, _ = dst["items"].(schema)
	}

	return nil
}
