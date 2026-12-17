// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import (
	"fmt"
	"strconv"
	"strings"
)

// knownSchemaKeywords enumerates JSON Schema keywords excluded from "other keywords" listing.
var knownSchemaKeywords = map[string]struct{}{
	"$schema": {},
	"$id":     {},
	"id":      {},
	"$ref":    {},

	"$dynamicRef":      {},
	"$recursiveRef":    {},
	"$vocabulary":      {},
	"$anchor":          {},
	"$dynamicAnchor":   {},
	"$recursiveAnchor": {},
	"$comment":         {},

	"$defs":       {},
	"definitions": {},
	"type":        {},
	"title":       {},
	"description": {},
	"default":     {},
	"examples":    {},
	"enum":        {},
	"const":       {},
	"format":      {},

	"allOf": {},
	"anyOf": {},
	"oneOf": {},
	"not":   {},
	"if":    {},
	"then":  {},
	"else":  {},

	"properties":            {},
	"patternProperties":     {},
	"additionalProperties":  {},
	"unevaluatedProperties": {},
	"propertyNames":         {},
	"required":              {},
	"dependentRequired":     {},
	"dependentSchemas":      {},
	"dependencies":          {},
	"minProperties":         {},
	"maxProperties":         {},

	"items":            {},
	"prefixItems":      {},
	"additionalItems":  {},
	"contains":         {},
	"unevaluatedItems": {},
	"minItems":         {},
	"maxItems":         {},
	"uniqueItems":      {},
	"minContains":      {},
	"maxContains":      {},

	"minimum":          {},
	"maximum":          {},
	"exclusiveMinimum": {},
	"exclusiveMaximum": {},
	"multipleOf":       {},
	"minLength":        {},
	"maxLength":        {},
	"pattern":          {},

	"readOnly":         {},
	"writeOnly":        {},
	"deprecated":       {},
	"contentEncoding":  {},
	"contentMediaType": {},
	"contentSchema":    {},
}

// internalSchemaKeywords enumerates renderer-specific schema keywords hidden by default.
var internalSchemaKeywords = map[string]struct{}{
	"x-order": {},
}

// schemaAttributes renders flat attribute list for one schema node.
func schemaAttributes(
	node schemaValue,
	required *bool,
	disableOtherKeywords, showInternalKeywords bool,
) []attributeView {
	out := make([]attributeView, 0, 8)

	if node.Bool != nil {
		if required != nil {
			out = append(out, attributeView{Name: "Required", Value: yesNo(*required)})
		}

		out = append(out, attributeView{Name: "Boolean schema", Value: strconv.FormatBool(*node.Bool)})

		return out
	}

	obj := node.Object
	if obj == nil {
		if required != nil {
			out = append(out, attributeView{Name: "Required", Value: yesNo(*required)})
		}

		return out
	}

	if typeText := typeString(obj["type"]); typeText != "" {
		out = append(out, attributeView{Name: "Type", Value: inlineCodeValue(typeText)})
	}

	if required != nil {
		out = append(out, attributeView{Name: "Required", Value: yesNo(*required)})
	}

	if value := asString(obj["$ref"]); value != "" {
		out = append(out, attributeView{Name: "Reference", Value: formatReferenceValue(value)})
	}

	if value := asString(obj["$dynamicRef"]); value != "" {
		out = append(out, attributeView{Name: "Dynamic reference", Value: inlineCodeValue(value)})
	}

	if value := asString(obj["$recursiveRef"]); value != "" {
		out = append(out, attributeView{Name: "Recursive reference", Value: inlineCodeValue(value)})
	}

	if value := asString(obj["$anchor"]); value != "" {
		out = append(out, attributeView{Name: "Anchor", Value: inlineCodeValue(value)})
	}

	if value := asString(obj["$dynamicAnchor"]); value != "" {
		out = append(out, attributeView{Name: "Dynamic anchor", Value: inlineCodeValue(value)})
	}

	if value := asString(obj["$recursiveAnchor"]); value != "" {
		out = append(out, attributeView{Name: "Recursive anchor", Value: inlineCodeValue(value)})
	}

	if value := asString(obj["title"]); value != "" {
		out = append(out, attributeView{Name: "Title", Value: inlineCodeValue(value)})
	}

	if value, ok := obj["default"]; ok {
		out = append(out, attributeView{Name: "Default", Value: formatAnnotationValue(value)})
	}

	if enum := asSlice(obj["enum"]); len(enum) > 0 {
		out = append(out, attributeView{Name: "Enum", Value: formatAnnotationValueList(enum, "value")})
	}

	if value, ok := obj["const"]; ok {
		out = append(out, attributeView{Name: "Const", Value: formatAnnotationValue(value)})
	}

	if examples := asSlice(obj["examples"]); len(examples) > 0 {
		out = append(out, attributeView{Name: "Examples", Value: formatAnnotationValueList(examples, "example")})
	}

	if value := asString(obj["format"]); value != "" {
		out = append(out, attributeView{Name: "Format", Value: inlineCodeValue(value)})
	}

	if value, ok := asBool(obj["readOnly"]); ok {
		out = append(out, attributeView{Name: "Read only", Value: yesNo(value)})
	}

	if value, ok := asBool(obj["writeOnly"]); ok {
		out = append(out, attributeView{Name: "Write only", Value: yesNo(value)})
	}

	if value, ok := asBool(obj["deprecated"]); ok {
		out = append(out, attributeView{Name: "Deprecated", Value: yesNo(value)})
	}

	if value := asString(obj["contentEncoding"]); value != "" {
		out = append(out, attributeView{Name: "Content encoding", Value: inlineCodeValue(value)})
	}

	if value := asString(obj["contentMediaType"]); value != "" {
		out = append(out, attributeView{Name: "Content media type", Value: inlineCodeValue(value)})
	}

	if value, ok := obj["contentSchema"]; ok {
		out = appendSchemaLikeAttributes(out, "Content schema", value)
	}

	if value, ok := obj["items"]; ok {
		out = appendSchemaLikeAttributes(out, "Items", value)
	}

	if value, ok := obj["prefixItems"]; ok {
		out = appendSchemaLikeAttributes(out, "Prefix items", value)
	}

	if value, ok := obj["additionalItems"]; ok {
		out = appendSchemaLikeAttributes(out, "Additional items", value)
	}

	if value, ok := obj["contains"]; ok {
		out = appendSchemaLikeAttributes(out, "Contains", value)
	}

	if value, ok := obj["unevaluatedItems"]; ok {
		out = appendSchemaLikeAttributes(out, "Unevaluated items", value)
	}

	if properties := mapSchemaValues(obj["properties"]); len(properties) > 0 {
		out = append(out, attributeView{Name: "Properties", Value: strconv.Itoa(len(properties))})
	}

	if properties := mapSchemaValues(obj["patternProperties"]); len(properties) > 0 {
		out = append(out, attributeView{Name: "Pattern properties", Value: strconv.Itoa(len(properties))})
	}

	if value, ok := obj["additionalProperties"]; ok {
		out = appendSchemaLikeAttributes(out, "Additional properties", value)
	}

	if value, ok := obj["unevaluatedProperties"]; ok {
		out = appendSchemaLikeAttributes(out, "Unevaluated properties", value)
	}

	if value, ok := obj["propertyNames"]; ok {
		out = appendSchemaLikeAttributes(out, "Property names", value)
	}

	if value, ok := obj["dependentRequired"]; ok {
		out = append(out, attributeView{Name: "Dependent required", Value: inlineCodeValue(value)})
	}

	if values := mapSchemaValues(obj["dependentSchemas"]); len(values) > 0 {
		out = append(out, attributeView{Name: "Dependent schemas", Value: strconv.Itoa(len(values))})
	}

	if value, ok := obj["dependencies"]; ok {
		out = append(out, attributeView{Name: "Dependencies", Value: inlineCodeValue(value)})
	}

	if composition := compositionSummary(obj); composition != "" {
		out = append(out, attributeView{Name: "Composition", Value: composition})
	}

	if conditional := conditionalSummary(obj); conditional != "" {
		out = append(out, attributeView{Name: "Conditional", Value: conditional})
	}

	if _, ok := obj["not"]; ok {
		out = appendSchemaLikeAttributes(out, "Not", obj["not"])
	}

	if constraints := constraintList(obj); len(constraints) > 0 {
		out = append(out, attributeView{Name: "Constraints", Value: strings.Join(constraints, "; ")})
	}

	if value := asString(obj["$comment"]); value != "" {
		out = append(out, attributeView{Name: "Comment", Value: inlineCodeValue(value)})
	}

	if !disableOtherKeywords {
		other := otherKeywordList(obj, showInternalKeywords)
		if len(other) > 0 {
			out = append(out, attributeView{Name: "Other keywords", Value: strings.Join(other, "; ")})
		}
	}

	return out
}

// appendSchemaLikeAttributes expands schema-like keywords into readable rows.
func appendSchemaLikeAttributes(out []attributeView, name string, value any) []attributeView {
	appendNamed := func(suffix string, value string) {
		key := name
		if suffix != "" {
			key += " " + suffix
		}

		out = append(out, attributeView{Name: key, Value: value})
	}

	switch typed := value.(type) {
	case bool:
		appendNamed("", "boolean schema="+strconv.FormatBool(typed))

		return out

	case map[string]any:
		appended := false

		if ref := asString(typed["$ref"]); ref != "" {
			appendNamed("reference", formatReferenceValue(ref))

			appended = true
		}

		if ref := asString(typed["$dynamicRef"]); ref != "" {
			appendNamed("dynamic reference", inlineCodeValue(ref))

			appended = true
		}

		if ref := asString(typed["$recursiveRef"]); ref != "" {
			appendNamed("recursive reference", inlineCodeValue(ref))

			appended = true
		}

		if typedType := typeString(typed["type"]); typedType != "" {
			appendNamed("type", inlineCodeValue(typedType))

			appended = true
		}

		if value, ok := typed["default"]; ok {
			appendNamed("default", formatAnnotationValue(value))

			appended = true
		}

		if value, ok := typed["const"]; ok {
			appendNamed("const", formatAnnotationValue(value))

			appended = true
		}

		if enum := asSlice(typed["enum"]); len(enum) > 0 {
			appendNamed("enum", formatAnnotationValueList(enum, "value"))

			appended = true
		}

		if examples := asSlice(typed["examples"]); len(examples) > 0 {
			appendNamed("examples", formatAnnotationValueList(examples, "example"))

			appended = true
		}

		if format := asString(typed["format"]); format != "" {
			appendNamed("format", inlineCodeValue(format))

			appended = true
		}

		if constraints := constraintList(typed); len(constraints) > 0 {
			appendNamed("constraints", strings.Join(constraints, "; "))

			appended = true
		}

		if composition := compositionSummary(typed); composition != "" {
			appendNamed("composition", composition)

			appended = true
		}

		if conditional := conditionalSummary(typed); conditional != "" {
			appendNamed("conditional", conditional)

			appended = true
		}

		if !appended {
			appendNamed("", "inline schema")
		}

		return out

	case []any:
		appendNamed("", summarizeSchemaList(typed))

		return out

	default:
		appendNamed("", inlineCodeValue(typed))

		return out
	}
}

// formatReferenceValue renders local definition reference in explicit readable form.
func formatReferenceValue(ref string) string {
	normalized := strings.TrimSpace(ref)
	if normalized == "" {
		return "``"
	}

	defName := rootDefinitionName(normalized)
	if defName == "" {
		return inlineCodeValue(normalized)
	}

	return fmt.Sprintf(
		"[%s](#%s) (%s)",
		inlineCodeValue(defName),
		markdownHeadingAnchor(defName),
		inlineCodeValue(normalized),
	)
}

// summarizeSchemaLike provides compact markdown text for schema-like value.
func summarizeSchemaLike(value any) string {
	switch typed := value.(type) {
	case bool:
		return "boolean schema=" + strconv.FormatBool(typed)

	case map[string]any:
		parts := make([]string, 0, 5)

		if ref := asString(typed["$ref"]); ref != "" {
			parts = append(parts, "reference `"+escapeInline(ref)+"`")
		}

		if ref := asString(typed["$dynamicRef"]); ref != "" {
			parts = append(parts, "dynamicRef `"+escapeInline(ref)+"`")
		}

		if ref := asString(typed["$recursiveRef"]); ref != "" {
			parts = append(parts, "recursiveRef `"+escapeInline(ref)+"`")
		}

		if typedType := typeString(typed["type"]); typedType != "" {
			parts = append(parts, "schema type `"+escapeInline(typedType)+"`")
		}

		if value, ok := typed["default"]; ok {
			parts = append(parts, "default "+formatAnnotationValue(value))
		}

		if value, ok := typed["const"]; ok {
			parts = append(parts, "const "+formatAnnotationValue(value))
		}

		if enum := asSlice(typed["enum"]); len(enum) > 0 {
			parts = append(parts, "enum "+formatAnnotationValueList(enum, "value"))
		}

		if examples := asSlice(typed["examples"]); len(examples) > 0 {
			parts = append(parts, "examples "+formatAnnotationValueList(examples, "example"))
		}

		if format := asString(typed["format"]); format != "" {
			parts = append(parts, "format `"+escapeInline(format)+"`")
		}

		if constraints := constraintList(typed); len(constraints) > 0 {
			parts = append(parts, "constraints "+strings.Join(constraints, ", "))
		}

		if composition := compositionSummary(typed); composition != "" {
			parts = append(parts, "composition "+composition)
		}

		if conditional := conditionalSummary(typed); conditional != "" {
			parts = append(parts, "conditional "+conditional)
		}

		if len(parts) == 0 {
			return "inline schema"
		}

		return strings.Join(parts, "; ")

	case []any:
		return summarizeSchemaList(typed)

	default:
		return inlineCodeValue(typed)
	}
}

// summarizeSchemaList provides compact markdown text for schema tuple lists.
func summarizeSchemaList(items []any) string {
	if len(items) == 0 {
		return "schema list (0)"
	}

	const previewLimit = 3

	preview := min(len(items), previewLimit)

	parts := make([]string, 0, preview+1)
	for index := range preview {
		parts = append(parts, "#"+strconv.Itoa(index+1)+" "+summarizeSchemaLike(items[index]))
	}

	if len(items) > preview {
		parts = append(parts, "... +"+strconv.Itoa(len(items)-preview))
	}

	return "schema list (" + strconv.Itoa(len(items)) + "): " + strings.Join(parts, "; ")
}

// compositionSummary renders one-line summary for allOf/anyOf/oneOf combinations.
func compositionSummary(node map[string]any) string {
	var items []string

	if oneOf := asSlice(node["oneOf"]); len(oneOf) > 0 {
		items = append(items, alternativeSummary("oneOf", "Exactly one required", oneOf))
	}

	if anyOf := asSlice(node["anyOf"]); len(anyOf) > 0 {
		items = append(items, alternativeSummary("anyOf", "At least one required", anyOf))
	}

	if allOf := asSlice(node["allOf"]); len(allOf) > 0 {
		items = append(items, "allOf="+strconv.Itoa(len(allOf)))
	}

	return strings.Join(items, "; ")
}

// conditionalSummary renders one-line summary for if/then/else usage.
func conditionalSummary(node map[string]any) string {
	var items []string

	if _, ok := node["if"]; ok {
		items = append(items, "if")
	}

	if _, ok := node["then"]; ok {
		items = append(items, "then")
	}

	if _, ok := node["else"]; ok {
		items = append(items, "else")
	}

	return strings.Join(items, ", ")
}

// constraintList renders numeric and string constraints as deterministic key/value pairs.
func constraintList(node map[string]any) []string {
	keys := [...]string{
		"minimum",
		"maximum",
		"exclusiveMinimum",
		"exclusiveMaximum",
		"multipleOf",
		"minLength",
		"maxLength",
		"pattern",
		"minItems",
		"maxItems",
		"uniqueItems",
		"minContains",
		"maxContains",
		"minProperties",
		"maxProperties",
	}

	var out []string

	for _, key := range keys {
		value, ok := node[key]
		if !ok {
			continue
		}

		if out == nil {
			out = make([]string, 0, len(keys))
		}

		out = append(out, inlineCodeValue(key+"="+inlineValueText(value)))
	}

	return out
}

// otherKeywordList lists non-standard keywords that were not rendered in known sections.
func otherKeywordList(node map[string]any, showInternalKeywords bool) []string {
	if len(node) == 0 {
		return nil
	}

	out := make([]string, 0)

	for _, key := range sortedKeys(node) {
		if _, ok := knownSchemaKeywords[key]; ok {
			continue
		}

		if !showInternalKeywords {
			if _, ok := internalSchemaKeywords[key]; ok {
				continue
			}
		}

		out = append(out, key+"="+annotationValueText(node[key]))
	}

	return out
}

// typeString converts JSON Schema type field to display string.
func typeString(value any) string {
	if value == nil {
		return ""
	}

	switch typed := value.(type) {
	case string:
		return typed

	default:
		return mustJSONInline(typed)
	}
}

// yesNo renders bool as "yes" or "no".
func yesNo(value bool) string {
	if value {
		return "yes"
	}

	return "no"
}

// formatAnnotationValue renders scalar annotations inline
// and summarizes structured annotations so document attributes remain readable.
func formatAnnotationValue(value any) string {
	if isScalarAnnotationValue(value) {
		return inlineCodeValue(value)
	}

	return "`" + summarizeAnnotationValue(value) + "`"
}

// formatAnnotationValueList renders scalar values and counts structured ones.
// String values are rendered without JSON quotes for readability.
func formatAnnotationValueList(values []any, structuredLabel string) string {
	parts := make([]string, 0, len(values))
	structured := 0

	for _, item := range values {
		if isScalarAnnotationValue(item) {
			parts = append(parts, inlineCodeValue(item))

			continue
		}

		structured++
	}

	if structured > 0 {
		label := structuredLabel
		if structured != 1 {
			label += "s"
		}

		parts = append(parts, strconv.Itoa(structured)+" structured "+label)
	}

	return strings.Join(parts, ", ")
}

// summarizeAnnotationValue returns a stable description for structured values.
func summarizeAnnotationValue(value any) string {
	switch value.(type) {
	case map[string]any:
		return "structured object"

	case []any:
		return "structured array"

	default:
		return "structured value"
	}
}

// annotationValueText renders values for the generic "Other keywords" row.
func annotationValueText(value any) string {
	if isScalarAnnotationValue(value) {
		return inlineValueText(value)
	}

	return summarizeAnnotationValue(value)
}

// inlineCodeValue renders value as inline code token.
func inlineCodeValue(value any) string {
	return "`" + escapeInline(inlineValueText(value)) + "`"
}

// inlineValueText renders value text without JSON quotes for strings.
func inlineValueText(value any) string {
	if text, ok := value.(string); ok {
		return text
	}

	return mustJSONInline(value)
}

// alternativeSummary expands pure presence groups without obscuring additional constraints.
func alternativeSummary(keyword, label string, branches []any) string {
	groups := make([]string, 0, len(branches))
	for _, branch := range branches {
		obj, _ := branch.(map[string]any)
		required := asStringSlice(obj["required"])

		if len(required) == 0 || len(otherKeywordListForGroup(obj)) > 0 {
			return keyword + "=" + strconv.Itoa(len(branches))
		}

		var names []string

		for _, key := range required {
			names = append(names, inlineCodeValue(key))
		}

		groups = append(groups, strings.Join(names, " and "))
	}

	return label + ": " + strings.Join(groups, ", ")
}

// otherKeywordListForGroup excludes annotations that do not restrict an alternative.
func otherKeywordListForGroup(obj map[string]any) []string {
	var out []string

	for k := range obj {
		switch k {
		case "title", "description", "required":

		default:
			out = append(out, k)
		}
	}

	return out
}
