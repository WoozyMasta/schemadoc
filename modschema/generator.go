// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/internal/typegen"
)

const (
	// CommentModeRaw preserves comments from Go source.
	CommentModeRaw CommentMode = "raw"
	// CommentModePlain renders Go doc comments as canonical plain text.
	CommentModePlain CommentMode = "plain"
)

// CommentMode selects how Go comments become schema descriptions.
type CommentMode string

// Source selects the module and package to inspect for one schema.
type Source struct {
	// Options specifies the root type and schema generation policy.
	goschema.Options

	// Module is a local directory (default ".") or a versioned module path.
	Module string

	// Package is the import path of the target package. The default is the module root.
	Package string

	// Comments selects raw or plain Go documentation. The default is raw.
	Comments CommentMode
}

// Generator caches immutable package snapshots until Reset.
//
// Its zero value is ready for use.
// Call Reset after changing source files, dependencies or build settings.
type Generator struct {
	packages map[resolvedTarget]*typegen.Source // Shared syntax and type information, independent of output options.
	mu       contextGate                        // Serializes loads and lets waiting requests cancel.
}

// Generate builds one schema without executing target package initializers.
//
//nolint:gocritic // Preserve the public value API and isolate caller options.
func (generator *Generator) Generate(ctx context.Context, source Source) ([]byte, string, error) {
	if err := generator.mu.lock(ctx); err != nil {
		return nil, "", err
	}

	defer generator.mu.unlock()

	if source.Comments != "" && source.Comments != CommentModeRaw && source.Comments != CommentModePlain {
		return nil, "", fmt.Errorf("%w %q: expected raw or plain", ErrInvalidCommentMode, source.Comments)
	}

	typegen.NormalizeOptions(&source.Options)

	if err := typegen.ValidateOptions(&source.Options); err != nil {
		return nil, "", err
	}

	target, err := resolveTarget(&source)
	if err != nil {
		return nil, "", err
	}

	if target.Source == moduleSourceLocal {
		dir, err := filepath.EvalSymlinks(filepath.FromSlash(target.ModuleDir))
		if err != nil {
			return nil, "", fmt.Errorf("resolve canonical module directory: %w", err)
		}

		target.ModuleDir = dir
	}

	src := generator.packages[target]
	if src == nil {
		src, err = loadSource(ctx, target)
		if err != nil {
			return nil, "", errors.Join(err, ctx.Err())
		}

		if generator.packages == nil {
			generator.packages = make(map[resolvedTarget]*typegen.Source)
		}

		generator.packages[target] = src
	}

	// Comment rendering varies by request. Keep the cached indexes immutable.
	snapshot := *src
	snapshot.PlainComments = source.Comments == CommentModePlain

	data, err := typegen.BuildSchema(ctx, &snapshot, &source.Options)
	if err != nil || ctx.Err() != nil {
		return nil, "", errors.Join(err, ctx.Err())
	}

	return data, "module:" + src.Path() + "." + source.Type, nil
}

// Reset waits for any active request and drops cached package snapshots.
// The next request reloads source files and their dependencies.
func (generator *Generator) Reset() {
	generator.mu.channel() <- struct{}{}
	defer generator.mu.unlock()

	generator.packages = nil
}
