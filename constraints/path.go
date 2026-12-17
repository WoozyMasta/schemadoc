// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package constraints

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/woozymasta/schemadoc/internal/pointer"
)

// Path identifies a location in a decoded JSON instance. Its zero value is the root.
type Path struct {
	steps []step // Container kinds distinguish array indices from numeric object keys.
}

// step preserves the original pointer token.
type step struct {
	token string // Unescaped key or decimal index.
	index bool   // The parent was an array.
}

// Pointer returns an RFC 6901 pointer without a URI fragment prefix.
func (p Path) Pointer() string {
	var out strings.Builder

	for _, s := range p.steps {
		out.WriteByte('/')
		out.WriteString(pointer.Escape(s.token))
	}

	return out.String()
}

// MarshalText serializes a path as a JSON Pointer.
func (p Path) MarshalText() ([]byte, error) {
	return []byte(p.Pointer()), nil
}

// String returns a diagnostic path with concrete array indices.
func (p Path) String() string {
	return p.display(false)
}

// Pattern returns the field lookup path with [] in place of each index.
func (p Path) Pattern() string {
	return p.display(true)
}

// display quotes property names that could be confused with navigation.
func (p Path) display(pattern bool) string {
	var out strings.Builder

	out.WriteByte('$')

	for _, s := range p.steps {
		if !s.index {
			out.WriteString(propertySuffix(s.token))

			continue
		}

		out.WriteByte('[')

		if !pattern {
			out.WriteString(s.token)
		}

		out.WriteByte(']')
	}

	return out.String()
}

// propertySuffix uses JSON quoting for punctuation, empty keys and numeric keys.
func propertySuffix(key string) string {
	simple := key != ""
	for i, r := range key {
		if !unicode.IsLetter(r) && r != '_' && (i == 0 || !unicode.IsDigit(r)) {
			simple = false

			break
		}
	}

	if simple {
		return "." + key
	}

	quoted, _ := json.Marshal(key)

	return "[" + string(quoted) + "]"
}

// locate records parent kinds during traversal and returns the addressed value.
func locate(node any, tokens []string) (Path, any) {
	p := Path{steps: make([]step, 0, len(tokens))}
	for _, token := range tokens {
		s := step{token: token}

		switch current := node.(type) {
		case []any:
			s.index = true
			index, err := strconv.Atoi(token)
			node = nil

			if err == nil && index >= 0 && index < len(current) {
				node = current[index]
			}

		case map[string]any:
			node = current[token]

		default:
			node = nil
		}

		p.steps = append(p.steps, s)
	}

	return p, node
}

// comparePaths sorts array indices numerically and object names lexically.
func comparePaths(a, b Path) int {
	return slices.CompareFunc(a.steps, b.steps, func(x, y step) int {
		if x.index && y.index {
			if c := cmp.Compare(len(x.token), len(y.token)); c != 0 {
				return c
			}
		}

		return strings.Compare(x.token, y.token)
	})
}
