// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"context"
	"go/types"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/internal/typegen"
	document "github.com/woozymasta/schemadoc/schema"
)

// GenerateDocument derives an editable schema without executing the target module.
//
//nolint:gocritic // Match Generate and isolate the caller's option values.
func GenerateDocument(ctx context.Context, source Source) (*document.Document, error) {
	var generator Generator

	return generator.GenerateDocument(ctx, source)
}

// GenerateDocument uses the current package snapshot and returns an independent document.
//
//nolint:gocritic // Match Generate and isolate the caller's option values.
func (generator *Generator) GenerateDocument(
	ctx context.Context,
	source Source,
) (*document.Document, error) {
	data, _, err := generator.Generate(ctx, source)
	if err != nil {
		return nil, err
	}

	return document.Parse(data)
}

// FromType builds a document directly from a concrete checked Go type.
//
// Module loading, declaration comments and source-only methods are skipped.
// Type overrides the root name. Unnamed roots default to Root without an ID.
//
//nolint:gocritic // Match Generate and isolate the caller's option values.
func FromType(ctx context.Context, typ types.Type, options goschema.Options) (*document.Document, error) {
	return typegen.FromType(ctx, typ, options)
}
