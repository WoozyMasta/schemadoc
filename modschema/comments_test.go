// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestCommentModeValidation rejects unknown modes before loading a module.
func TestCommentModeValidation(t *testing.T) {
	t.Parallel()

	for _, mode := range []CommentMode{"invalid", "RAW", " plain "} {
		options := Source{
			Module:   "missing-module",
			Comments: mode,
		}
		_, _, err := Generate(t.Context(), options)

		if !errors.Is(err, ErrInvalidCommentMode) {
			t.Fatalf("Generate(%q) error = %v, want ErrInvalidCommentMode", mode, err)
		}
	}
}

// TestGenerate_CommentModes compares raw and normalized field documentation.
func TestGenerate_CommentModes(t *testing.T) {
	t.Parallel()

	moduleDir, err := filepath.Abs(filepath.Join("testdata", "comments"))
	if err != nil {
		t.Fatal(err)
	}

	options := Source{Module: moduleDir, Options: goschema.Options{Type: "Config"}}

	defaultSchema, _, err := Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	options.Comments = CommentModeRaw

	rawSchema, _, err := Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(defaultSchema, rawSchema) {
		t.Fatal("default and explicit raw schemas differ")
	}

	options.Comments = CommentModePlain

	plainSchema, _, err := Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	var schema struct {
		Defs map[string]struct {
			Description string `json:"description"`
			Properties  map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
		} `json:"$defs"`
	}

	if err := json.Unmarshal(plainSchema, &schema); err != nil {
		t.Fatal(err)
	}

	config := schema.Defs["Config"]
	want := `Text spans physically wrapped source lines with SomeType and SomeType.Method.
See the guide (https://example.com/guide) and https://example.com/auto.
Allowed usage patterns:
Supported values:
- First item wrapped onto a second line.
- Second item.
Steps:
3. First step.
4. Second step.
Example:
    first()
    second()`

	if got := config.Properties["text"].Description; got != want {
		t.Fatalf("plain description = %q, want %q", got, want)
	}

	if got := config.Properties["tagged"].Description; got != "Keep [SomeType] and  double spaces." {
		t.Fatalf("struct tag description changed: %q", got)
	}

	if config.Description != "Config describes a comment normalization fixture." {
		t.Fatalf("type synopsis changed: %q", config.Description)
	}
}
