// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/woozymasta/schemadoc/internal/pointer"
)

const (
	// schemaReferenceExternal marks a reference outside the current document.
	schemaReferenceExternal schemaReferenceErrorKind = "external"
	// schemaReferenceUnresolved marks a missing reference target.
	schemaReferenceUnresolved schemaReferenceErrorKind = "unresolved"
	// schemaReferenceInvalid marks a malformed reference.
	schemaReferenceInvalid schemaReferenceErrorKind = "invalid-pointer"
	// schemaReferenceUnsupported marks a reference form the resolver cannot evaluate.
	schemaReferenceUnsupported schemaReferenceErrorKind = "unsupported"
	// schemaReferenceCycle marks a repeated target on the active traversal path.
	schemaReferenceCycle schemaReferenceErrorKind = "cycle"
)

// schemaReferenceErrorKind identifies a local-reference resolution failure.
type schemaReferenceErrorKind string

// schemaReferenceError carries machine-readable reference failure details.
type schemaReferenceError struct {
	Cause     error                    // underlying lookup or decoding failure
	Kind      schemaReferenceErrorKind // classification used for sentinel matching
	Reference string                   // original reference text
	Path      schemaPath               // logical location of the referring schema
}

// localSchemaResolver resolves local JSON Pointer references in one document.
type localSchemaResolver struct {
	root any // decoded document used as the JSON Pointer base
}

// Error implements error.
func (err *schemaReferenceError) Error() string {
	if err == nil {
		return "<nil>"
	}

	message := "resolve schema reference"

	switch err.Kind {
	case schemaReferenceExternal:
		message = "external schema reference is unsupported"

	case schemaReferenceUnresolved:
		message = "schema reference target was not found"

	case schemaReferenceInvalid:
		message = "schema reference contains an invalid JSON pointer"

	case schemaReferenceUnsupported:
		message = "schema reference form is unsupported"

	case schemaReferenceCycle:
		message = "schema reference cycle detected"
	}

	if err.Reference != "" {
		message += " " + strconv.Quote(err.Reference)
	}

	if err.Cause != nil {
		message += ": " + err.Cause.Error()
	}

	return message
}

// Is maps structured failures to public sentinel errors.
func (err *schemaReferenceError) Is(target error) bool {
	switch target {
	case ErrExternalSchemaReference:
		return err.Kind == schemaReferenceExternal

	case ErrUnresolvedSchemaReference:
		return err.Kind == schemaReferenceUnresolved

	case ErrInvalidSchemaPointer:
		return err.Kind == schemaReferenceInvalid

	case ErrUnsupportedSchemaReference:
		return err.Kind == schemaReferenceUnsupported

	case ErrSchemaReferenceCycle:
		return err.Kind == schemaReferenceCycle

	default:
		return false
	}
}

// newLocalSchemaResolver creates a resolver without network access.
func newLocalSchemaResolver(root any) localSchemaResolver {
	return localSchemaResolver{
		root: root,
	}
}

// lookup resolves one local JSON Pointer without following a target $ref.
func (resolver localSchemaResolver) lookup(ref string) (schemaValue, error) {
	ref = strings.TrimSpace(ref)

	path, err := parseLocalJSONPointer(ref)
	if err != nil {
		return schemaValue{}, err
	}

	current := resolver.root
	for _, segment := range path.segments {
		switch typed := current.(type) {
		case map[string]any:
			value, ok := typed[segment.value]
			if !ok {
				return schemaValue{}, &schemaReferenceError{
					Kind:      schemaReferenceUnresolved,
					Reference: ref,
					Path:      path,
				}
			}

			current = value

		case []any:
			index, indexErr := jsonPointerArrayIndex(segment.value, len(typed))
			if indexErr != nil {
				return schemaValue{}, &schemaReferenceError{
					Kind:      schemaReferenceUnresolved,
					Reference: ref,
					Path:      path,
					Cause:     indexErr,
				}
			}

			current = typed[index]

		default:
			return schemaValue{}, &schemaReferenceError{
				Kind:      schemaReferenceUnresolved,
				Reference: ref,
				Path:      path,
			}
		}
	}

	value, ok := toSchemaValue(current)
	if !ok {
		return schemaValue{}, &schemaReferenceError{
			Kind:      schemaReferenceUnresolved,
			Reference: ref,
			Path:      path,
			Cause:     fmt.Errorf("target has type %T", current),
		}
	}

	return value, nil
}

// parseLocalJSONPointer validates and decodes a local JSON Pointer reference.
func parseLocalJSONPointer(ref string) (schemaPath, error) {
	if ref == "#" {
		return schemaPath{}, nil
	}

	if !strings.HasPrefix(ref, "#/") {
		if strings.HasPrefix(ref, "#") {
			return schemaPath{}, &schemaReferenceError{
				Kind:      schemaReferenceUnsupported,
				Reference: ref,
			}
		}

		return schemaPath{}, &schemaReferenceError{
			Kind:      schemaReferenceExternal,
			Reference: ref,
		}
	}

	tokens, err := pointer.Fragment(ref)
	if err != nil {
		return schemaPath{}, &schemaReferenceError{
			Kind:      schemaReferenceInvalid,
			Reference: ref,
			Cause:     err,
		}
	}

	path := schemaPath{}
	for _, token := range tokens {
		path = path.appendProperty(token)
	}

	return path, nil
}

// jsonPointerArrayIndex parses the strict array-index form used by JSON Pointer.
func jsonPointerArrayIndex(token string, length int) (int, error) {
	if token == "" || (len(token) > 1 && token[0] == '0') {
		return 0, fmt.Errorf("invalid array index %q", token)
	}

	index, err := strconv.Atoi(token)
	if err != nil || index < 0 || index >= length {
		return 0, fmt.Errorf("array index %q is out of range", token)
	}

	return index, nil
}
