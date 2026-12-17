// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package goschema

import (
	"errors"
	"fmt"
	"go/token"
)

const (
	// CodeInvalidTag marks an invalid or conflicting field directive.
	CodeInvalidTag = "invalid_tag"
	// CodeInvalidSample marks an annotation rejected by the field schema.
	CodeInvalidSample = "invalid_sample"
	// CodeImpossibleConstraint marks a const or enum with no valid value.
	CodeImpossibleConstraint = "impossible_constraint"
)

var (
	// ErrInvalidSchema marks invalid generated schema documents.
	ErrInvalidSchema = errors.New("invalid generated schema")

	// ErrInvalidTypeNamerMode reports an unsupported schema definition naming mode.
	ErrInvalidTypeNamerMode = errors.New("invalid type namer mode")

	// ErrInvalidRootID reports an invalid canonical root schema identifier.
	ErrInvalidRootID = errors.New("invalid root schema id")

	// ErrInvalidTagMode reports an unknown schema tag grammar.
	ErrInvalidTagMode = errors.New("invalid schema tag mode")

	// ErrInvalidFieldTag reports conflicting or invalid field constraints.
	ErrInvalidFieldTag = errors.New("invalid schema field tag")
)

// FieldError identifies the Go declaration and JSON property that rejected a tag.
type FieldError struct {
	// Err preserves the original constraint or literal diagnostic.
	Err error

	// Code identifies the failure independently of its message.
	Code string

	// Path points to the generated schema location as a URI fragment.
	Path string

	// Keyword names the failed assertion when known.
	Keyword string

	// Definition identifies the type that owns the property.
	Definition string

	// Property is the serialized field name.
	Property string

	// Position locates the declaration in the original Go source.
	Position token.Position
}

// Error includes the source position for editor navigation.
func (e *FieldError) Error() string {
	return fmt.Sprintf("%s: %s: %s: %v", e.Position, e.Property, ErrInvalidFieldTag, e.Err)
}

// Unwrap keeps the detailed cause available to callers.
func (e *FieldError) Unwrap() error {
	return e.Err
}

// Is preserves the public sentinel used before structured diagnostics.
func (e *FieldError) Is(target error) bool {
	return target == ErrInvalidFieldTag
}
