// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"crypto/sha256"
	"fmt"
	"go/types"
	"path"
	"strings"
	"unicode"

	"github.com/woozymasta/schemadoc/goschema"
)

// definitionName qualifies imported names without changing local identifiers.
func (b *builder) definitionName(t *types.Named) string {
	obj := t.Obj()
	name := obj.Name()

	if t.TypeArgs().Len() > 0 {
		name = types.TypeString(t, func(p *types.Package) string {
			if p == obj.Pkg() {
				return ""
			}

			if b.options.TypeNamer == goschema.TypeNamerModeFull {
				return p.Path()
			}

			return p.Name()
		})
	}

	if obj.Pkg() == nil || obj.Pkg() == b.source.pkg {
		return name
	}

	pkg := obj.Pkg().Path()
	if b.options.TypeNamer == goschema.TypeNamerModeFull {
		digest := sha256.Sum256([]byte(pkg))

		return fmt.Sprintf("%s_%x_%s", sanitizeFullTypeNamePart(pkg), digest[:8], name)
	}

	return sanitizeTypeNamePart(path.Base(pkg)) + "_" + name
}

// fieldName transforms only names without an explicit JSON key.
func fieldName(name, mode string) string {
	switch mode {
	case "snake":
		return toSeparatedLower(name, '_')

	case "kebab":
		return toSeparatedLower(name, '-')

	case "lower":
		return strings.ToLower(name)

	default:
		return name
	}
}

// toSeparatedLower keeps the original letter-by-letter acronym convention.
func toSeparatedLower(name string, separator rune) string {
	var out []rune

	for index, r := range name {
		if unicode.IsUpper(r) {
			if index > 0 && len(out) > 0 && out[len(out)-1] != separator {
				out = append(out, separator)
			}

			out = append(out, unicode.ToLower(r))

			continue
		}

		out = append(out, unicode.ToLower(r))
	}

	return string(out)
}

// sanitizeTypeNamePart retains Unicode letters in package prefixes.
func sanitizeTypeNamePart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	var out []rune

	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, unicode.ToLower(r))

			continue
		}

		if len(out) > 0 && out[len(out)-1] != '_' {
			out = append(out, '_')
		}
	}

	return strings.Trim(string(out), "_")
}

// sanitizeFullTypeNamePart produces an ASCII import-path prefix without changing package mode.
func sanitizeFullTypeNamePart(value string) string {
	out := make([]byte, 0, len(value))

	for _, r := range value {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}

		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			out = append(out, string(r)...)
		} else if len(out) > 0 && out[len(out)-1] != '_' {
			out = append(out, '_')
		}
	}

	return strings.Trim(string(out), "_")
}
