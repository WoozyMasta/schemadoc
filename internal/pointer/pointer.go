// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package pointer separates JSON Pointer tokens from URI fragment encoding.
package pointer

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Tokens decodes a plain JSON Pointer, preserving empty keys and whitespace.
func Tokens(path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}

	if !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("invalid pointer %q", path)
	}

	parts := strings.Split(path[1:], "/")

	for i, p := range parts {
		for j := 0; j < len(p); j++ {
			if p[j] == '~' && (j+1 == len(p) || p[j+1] != '0' && p[j+1] != '1') {
				return nil, fmt.Errorf("invalid escape at byte %d", j)
			}
		}

		parts[i] = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
	}

	return parts, nil
}

// Fragment unescapes a URI fragment exactly once before splitting tokens.
func Fragment(ref string) ([]string, error) {
	if !strings.HasPrefix(ref, "#") {
		return nil, fmt.Errorf("external reference %q", ref)
	}

	path, err := url.PathUnescape(ref[1:])
	if err != nil || !utf8.ValidString(path) {
		return nil, fmt.Errorf("invalid fragment %q", ref)
	}

	return Tokens(path)
}

// Reference encodes decoded keys as a local URI fragment.
func Reference(parts ...string) string {
	var out strings.Builder

	out.WriteByte('#')

	for _, key := range parts {
		out.WriteByte('/')
		out.WriteString(url.PathEscape(Escape(key)))
	}

	return out.String()
}

// Escape quotes a single plain JSON Pointer token.
func Escape(key string) string {
	return strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
}
