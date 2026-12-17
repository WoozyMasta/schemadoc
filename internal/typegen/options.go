// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"fmt"
	"go/token"
	"net/url"
	"strings"
	"unicode"

	"github.com/woozymasta/schemadoc/goschema"
)

// ValidateOptions rejects invalid requests before package loading.
func ValidateOptions(options *goschema.Options) error {
	if err := validateTypeNamerMode(options.TypeNamer); err != nil {
		return err
	}

	if err := validateRootID(options.RootID); err != nil {
		return err
	}

	switch options.Tags {
	case goschema.TagsCompact, goschema.TagsSeparate, goschema.TagsDescription:

	default:
		return fmt.Errorf(
			"%w %q: expected compact, separate or description",
			goschema.ErrInvalidTagMode, options.Tags,
		)
	}

	switch options.KeyNamer {
	case "none", "snake", "kebab", "lower":

	default:
		return fmt.Errorf("unsupported key namer %q", options.KeyNamer)
	}

	if !token.IsIdentifier(options.Type) || options.Type == "_" {
		return fmt.Errorf("invalid Go type name %q", options.Type)
	}

	return nil
}

// validateTypeNamerMode rejects unsupported definition naming modes before package loading.
func validateTypeNamerMode(mode goschema.TypeNamerMode) error {
	switch mode {
	case goschema.TypeNamerModePackage, goschema.TypeNamerModeFull:
		return nil

	default:
		return fmt.Errorf("%w %q: expected package or full", goschema.ErrInvalidTypeNamerMode, mode)
	}
}

// validateRootID validates an optional canonical root schema identifier.
func validateRootID(rootID string) error {
	if rootID == "" {
		return nil
	}

	parsed, err := url.Parse(rootID)
	if err != nil ||
		!parsed.IsAbs() ||
		strings.Contains(rootID, "#") ||
		strings.IndexFunc(rootID, unicode.IsSpace) >= 0 {
		return fmt.Errorf(
			"%w %q: must be an absolute URI without a fragment",
			goschema.ErrInvalidRootID, rootID,
		)
	}

	return nil
}
