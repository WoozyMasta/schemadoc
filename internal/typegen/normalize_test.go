// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestNormalizeOptions checks shared defaults and whitespace handling.
func TestNormalizeOptions(t *testing.T) {
	t.Parallel()

	options := goschema.Options{RootID: " https://example.com/schema.json ", Type: " Config "}
	NormalizeOptions(&options)

	if options.Type != "Config" || options.RootID != "https://example.com/schema.json" ||
		options.KeyNamer != "none" || options.TypeNamer != goschema.TypeNamerModePackage ||
		options.Tags != goschema.TagsCompact {
		t.Fatalf("unexpected normalized options: %+v", options)
	}
}
