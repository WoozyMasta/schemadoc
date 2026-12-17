// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"strings"

	"github.com/woozymasta/schemadoc/goschema"
)

// NormalizeOptions applies defaults to a request-local copy.
func NormalizeOptions(options *goschema.Options) {
	options.Type = strings.TrimSpace(options.Type)
	options.KeyNamer = strings.ToLower(strings.TrimSpace(options.KeyNamer))

	if options.KeyNamer == "" {
		options.KeyNamer = "none"
	}

	if options.Tags == "" {
		options.Tags = goschema.TagsCompact
	}

	options.RootID = strings.TrimSpace(options.RootID)
	if options.TypeNamer == "" {
		options.TypeNamer = goschema.TypeNamerModePackage
	}
}
