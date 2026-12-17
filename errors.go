// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import "errors"

const (
	// ExampleUnsatisfiable means constraints are proven contradictory.
	ExampleUnsatisfiable ExampleErrorCode = "unsatisfiable"

	// ExampleUnresolvedRef means a local reference target is missing.
	ExampleUnresolvedRef ExampleErrorCode = "unresolved_reference"

	// ExampleExternalRef means a network or external resource is required.
	ExampleExternalRef ExampleErrorCode = "unsupported_external_reference"

	// ExampleUnsupportedRef means a valid local reference form is unsupported.
	ExampleUnsupportedRef ExampleErrorCode = "unsupported_reference"

	// ExampleInvalidRef means a local reference fragment is malformed.
	ExampleInvalidRef ExampleErrorCode = "invalid_reference"

	// ExampleRefCycle means recursion has no finite generated value.
	ExampleRefCycle ExampleErrorCode = "reference_recursion"

	// ExampleUnsupportedRequired means required semantics cannot be materialized.
	ExampleUnsupportedRequired ExampleErrorCode = "unsupported_required_semantics"

	// ExampleInvalidValue means synthesis produced an invalid value.
	ExampleInvalidValue ExampleErrorCode = "generated_value_invalid"

	// ExampleUnsupported means no safe synthesis strategy is implemented.
	ExampleUnsupported ExampleErrorCode = "unsupported_materialization"
)

var (
	// ErrReadSchemaFile is returned when schema file loading fails.
	ErrReadSchemaFile = errors.New("read schema file")

	// ErrExecuteMarkdownTemplate is returned when markdown template execution fails.
	ErrExecuteMarkdownTemplate = errors.New("execute markdown template")

	// ErrUnknownBuiltinTemplate is returned when requested built-in template name is not registered.
	ErrUnknownBuiltinTemplate = errors.New("unknown built-in template")

	// ErrDecodeSchema is returned when schema JSON decoding fails.
	ErrDecodeSchema = errors.New("decode schema")

	// ErrSchemaRootType is returned when schema root is not object or boolean.
	ErrSchemaRootType = errors.New("schema root must be object or boolean")

	// ErrParseTemplateMetadata is returned when template metadata is invalid.
	ErrParseTemplateMetadata = errors.New("parse template metadata")

	// ErrUnknownTemplatePostProcessor is returned for an unregistered processor.
	ErrUnknownTemplatePostProcessor = errors.New("unknown template post-processor")

	// ErrDuplicateTemplatePostProcessor is returned for a repeated processor.
	ErrDuplicateTemplatePostProcessor = errors.New("duplicate template post-processor")

	// ErrInvalidTemplateExtension is returned for an invalid output extension.
	ErrInvalidTemplateExtension = errors.New("invalid template output extension")

	// ErrUnknownExampleMode is returned when example generation mode is not supported.
	ErrUnknownExampleMode = errors.New("unknown example mode")

	// ErrUnknownExampleFormat is returned when example generation format is not supported.
	ErrUnknownExampleFormat = errors.New("unknown example format")

	// ErrEncodeExampleJSON is returned when generated example JSON encoding fails.
	ErrEncodeExampleJSON = errors.New("encode example json")

	// ErrEncodeExampleYAML is returned when generated example YAML encoding fails.
	ErrEncodeExampleYAML = errors.New("encode example yaml")

	// ErrExternalSchemaReference is returned when a reference leaves the document.
	ErrExternalSchemaReference = errors.New("external schema reference")

	// ErrUnresolvedSchemaReference is returned when a local reference target is missing.
	ErrUnresolvedSchemaReference = errors.New("unresolved schema reference")

	// ErrInvalidSchemaPointer is returned when a local JSON Pointer fragment is malformed.
	ErrInvalidSchemaPointer = errors.New("invalid schema JSON pointer")

	// ErrUnsupportedSchemaReference is returned for valid but unsupported local reference forms.
	ErrUnsupportedSchemaReference = errors.New("unsupported schema reference")

	// ErrSchemaReferenceCycle is returned when local references form a cycle.
	ErrSchemaReferenceCycle = errors.New("schema reference cycle")

	// ErrMaterializationUnsatisfiable is returned when no valid example exists.
	ErrMaterializationUnsatisfiable = errors.New("materialization is unsatisfiable")

	// ErrUnsupportedMaterialization is returned when generation lacks a safe strategy.
	ErrUnsupportedMaterialization = errors.New("materialization is unsupported")

	// ErrUnsupportedRequiredSemantics is returned for required constraints without a usable schema.
	ErrUnsupportedRequiredSemantics = errors.New("required semantics are unsupported")

	// ErrGeneratedValueInvalid is returned when synthesis produces an invalid value.
	ErrGeneratedValueInvalid = errors.New("generated value is invalid")
)

// ExampleErrorCode identifies a stable example-generation failure.
type ExampleErrorCode string

// ExampleError describes a deterministic example-generation failure.
type ExampleError struct {
	// Cause preserves the underlying validation or reference error.
	Cause error

	// Code identifies the specific failure for programmatic checks.
	Code ExampleErrorCode

	// Path reports the logical generation location and may end with a keyword.
	// It uses JSON Pointer escaping and represents array elements as "items".
	Path string
}

// Error reports the failure code, logical path and underlying cause.
func (err *ExampleError) Error() string {
	if err == nil {
		return "<nil>"
	}

	message := "materialize example: " + string(err.Code)
	if err.Path != "" {
		message += " at " + err.Path
	}

	if err.Cause != nil {
		message += ": " + err.Cause.Error()
	}

	return message
}

// Unwrap returns the underlying reference or validation failure.
func (err *ExampleError) Unwrap() error {
	if err == nil {
		return nil
	}

	return err.Cause
}

// Is maps example generation codes to public sentinel errors.
func (err *ExampleError) Is(target error) bool {
	if err == nil {
		return false
	}

	switch target {
	case ErrMaterializationUnsatisfiable:
		return err.Code == ExampleUnsatisfiable

	case ErrUnsupportedMaterialization:
		return err.Code == ExampleUnsupported

	case ErrUnsupportedRequiredSemantics:
		return err.Code == ExampleUnsupportedRequired

	case ErrUnsupportedSchemaReference:
		return err.Code == ExampleUnsupportedRef

	case ErrInvalidSchemaPointer:
		return err.Code == ExampleInvalidRef

	case ErrGeneratedValueInvalid:
		return err.Code == ExampleInvalidValue

	default:
		return false
	}
}
