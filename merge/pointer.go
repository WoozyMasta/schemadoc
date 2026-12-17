// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/woozymasta/schemadoc/internal/pointer"
)

// validatePointer validates JSON pointer syntax.
func validatePointer(path string) error {
	_, err := pointerTokens(path)

	return err
}

// pointerTokens decodes a plain pointer and preserves the merge error identity.
func pointerTokens(path string) ([]string, error) {
	parts, err := pointer.Tokens(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrInvalidJSONPointer, path)
	}

	return parts, nil
}

// nodeAtPointer resolves one node by JSON pointer.
func nodeAtPointer(root any, pointer string) (any, error) {
	tokens, err := pointerTokens(pointer)
	if err != nil {
		return nil, err
	}

	current := root
	for _, token := range tokens {
		switch typed := current.(type) {
		case map[string]any:
			next, exists := typed[token]
			if !exists {
				return nil, fmt.Errorf("pointer %q: key %q not found", pointer, token)
			}

			current = next

		case []any:
			index, parseErr := parseIndexToken(token, len(typed))
			if parseErr != nil {
				return nil, fmt.Errorf("pointer %q: %w", pointer, parseErr)
			}

			current = typed[index]

		default:
			return nil, fmt.Errorf("pointer %q: cannot step into %T", pointer, current)
		}
	}

	return current, nil
}

// setNodeAtPointer sets value by JSON pointer.
func setNodeAtPointer(root any, pointer string, value any) error {
	tokens, err := pointerTokens(pointer)
	if err != nil {
		return err
	}

	if len(tokens) == 0 {
		target, ok := root.(*any)
		if !ok {
			return errSetRootExpectedAny
		}

		*target = value

		return nil
	}

	current := root
	if typed, ok := current.(*any); ok {
		current = *typed
	}

	for index := 0; index < len(tokens)-1; index++ {
		token := tokens[index]

		switch typed := current.(type) {
		case *any:
			current = *typed

		case map[string]any:
			next, exists := typed[token]
			if !exists {
				created := make(map[string]any)
				typed[token] = created
				current = created

				continue
			}

			current = next

		case []any:
			itemIndex, parseErr := parseIndexToken(token, len(typed))
			if parseErr != nil {
				return fmt.Errorf("pointer %q: %w", pointer, parseErr)
			}

			current = typed[itemIndex]

		default:
			return fmt.Errorf("pointer %q: cannot step into %T", pointer, current)
		}
	}

	lastToken := tokens[len(tokens)-1]

	switch typed := current.(type) {
	case *any:
		object, ok := (*typed).(map[string]any)
		if !ok {
			return fmt.Errorf("pointer %q: cannot set key on %T", pointer, *typed)
		}

		object[lastToken] = value

	case map[string]any:
		typed[lastToken] = value

	case []any:
		itemIndex, parseErr := parseIndexToken(lastToken, len(typed))
		if parseErr != nil {
			return fmt.Errorf("pointer %q: %w", pointer, parseErr)
		}

		typed[itemIndex] = value

	default:
		return fmt.Errorf("pointer %q: cannot set value on %T", pointer, current)
	}

	return nil
}

// parseIndexToken parses array index token.
func parseIndexToken(token string, length int) (int, error) {
	if token == "-" {
		return 0, errAppendTokenNotSupported
	}

	index, err := strconv.Atoi(token)
	if err != nil {
		return 0, fmt.Errorf("invalid array index %q", token)
	}

	if index < 0 || index >= length {
		return 0, fmt.Errorf("array index %d out of range", index)
	}

	return index, nil
}

// normalizeTargetPointer normalizes target pointer for replace/merge ops.
func normalizeTargetPointer(pointer string) string {
	trimmed := strings.TrimSpace(pointer)
	if trimmed == "" {
		return ""
	}

	if !strings.HasPrefix(trimmed, "/") {
		return "/" + trimmed
	}

	return trimmed
}

// normalizeDefsTargetPointer normalizes target pointer for defs merge.
func normalizeDefsTargetPointer(pointer string) string {
	trimmed := strings.TrimSpace(pointer)
	if trimmed == "" {
		return "/$defs"
	}

	if !strings.HasPrefix(trimmed, "/") {
		return "/" + trimmed
	}

	return trimmed
}
