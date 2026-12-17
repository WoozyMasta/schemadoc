// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package goschema defines the options and diagnostics shared by modschema and reflectschema.
package goschema

import (
	"encoding/json"
	"go/types"

	document "github.com/woozymasta/schemadoc/schema"
)

const (
	// TypeNamerModePackage preserves package-base prefixes for external types.
	TypeNamerModePackage TypeNamerMode = "package"
	// TypeNamerModeFull uses full import paths and stable hashes for external types.
	TypeNamerModeFull TypeNamerMode = "full"
)

const (
	// TagsCompact interprets comma-separated jsonschema constraints.
	TagsCompact TagMode = "compact"
	// TagsSeparate reads a separate struct tag for each schema keyword.
	TagsSeparate TagMode = "separate"
	// TagsDescription treats jsonschema as a plain description.
	TagsDescription TagMode = "description"
)

// TagMode selects the interpretation of schema metadata on Go fields.
type TagMode string

// TypeNamerMode selects how external Go types are named in schema definitions.
type TypeNamerMode string

// Policy customizes both source and reflection generation.
// Explicit field tags take precedence over naming, nullability and presence defaults.
type Policy struct {
	// MapType returns a wire schema for a qualified Go type, or nil to infer it.
	MapType func(qualified string) (*document.Document, error)

	// PropertyType overrides a named struct's JSON property before tag processing.
	// Return nil to keep the inferred or source-declared wire type.
	PropertyType func(owner *types.Named, property string) (types.Type, error)

	// NameType replaces the proposed name of a non-root definition.
	NameType func(qualified, proposed string) string

	// NameField replaces the name of a field without an explicit JSON key.
	NameField func(goName string) string

	// Extend edits each complete definition before final validation.
	Extend func(name string, definition *document.Document) error

	// AllowAdditionalProperties opens generated struct schemas.
	AllowAdditionalProperties bool

	// RequiredFromTags makes only explicitly required fields mandatory.
	RequiredFromTags bool

	// NullablePointers accepts JSON null for pointer fields.
	NullablePointers bool

	// ExpandRoot exposes the root definition directly when it is not recursive.
	ExpandRoot bool

	// Anonymous suppresses the automatically derived schema ID.
	Anonymous bool

	// StrictWireTypes reports wire type keys unused by this generation.
	StrictWireTypes bool
}

// Options configures schema generation from source or reflected Go types.
type Options struct {
	// Policy supplies programmatic generation hooks and default behavior.
	Policy Policy

	// Examples supplies replacement sample lists keyed by definition and JSON property (e.g. Config.rules).
	Examples map[string][]any

	// WireTypes maps fully qualified Go type names to explicit JSON Schema objects.
	WireTypes map[string]json.RawMessage

	// Type selects the source type or overrides a reflected root name.
	Type string

	// KeyNamer controls names for fields without explicit JSON tags.
	KeyNamer string

	// TypeNamer controls external schema definition names.
	// Defaults to TypeNamerModePackage; target-package names remain unchanged.
	// Both naming modes reject definition-name collisions.
	TypeNamer TypeNamerMode

	// RootID overrides the generated root JSON Schema $id when non-empty.
	RootID string

	// Tags selects one tag grammar. The default is TagsCompact.
	Tags TagMode
}
