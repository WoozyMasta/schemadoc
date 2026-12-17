// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"context"
	"encoding/json"
	"errors"
	"go/token"
	"go/types"

	"github.com/woozymasta/schemadoc/goschema"
	document "github.com/woozymasta/schemadoc/schema"
)

// FromType builds a document directly from a concrete checked Go type.
//
// Module loading, declaration comments and source-only methods are skipped.
// Type overrides the root name. Unnamed roots default to Root without an ID.
//
//nolint:gocritic // Match Generate and isolate the caller's option values.
func FromType(ctx context.Context, typ types.Type, options goschema.Options) (*document.Document, error) {
	if typ == nil {
		return nil, errors.New("missing Go type")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	NormalizeOptions(&options)

	var pkg *types.Package

	if named, ok := types.Unalias(typ).(*types.Named); ok {
		pkg = named.Obj().Pkg()
		if options.Type == "" {
			options.Type = named.Obj().Name()
		}
	}

	if options.Type == "" {
		options.Type = "Root"
	}

	if pkg == nil {
		pkg = types.NewPackage("", "")
		options.Policy.Anonymous = true
	}

	if err := ValidateOptions(&options); err != nil {
		return nil, err
	}

	source := &Source{
		pkg:  pkg,
		fset: token.NewFileSet(),
	}
	obj := types.NewTypeName(token.NoPos, pkg, options.Type, typ)

	raw, err := buildType(ctx, source, &options, obj)
	if err != nil {
		return nil, err
	}

	return document.Parse(raw)
}

// extendDefinition isolates user edits from the builder's mutable definition graph.
func extendDefinition(name string, value schema, extend func(string, *document.Document) error) (schema, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	doc, err := document.Parse(raw)
	if err != nil {
		return nil, err
	}

	if err := extend(name, doc); err != nil {
		return nil, err
	}

	raw, err = json.Marshal(doc)
	if err != nil {
		return nil, err
	}

	return decodeWire(raw)
}
