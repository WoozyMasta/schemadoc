// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package wire exercises JSON wire shapes in the pipeline integration test.
package wire

import "net/url"

// Config covers special representations in a single document.
type Config struct {
	*Child
	Payload Box[int] `json:"payload"`
	URL     url.URL  `json:"url"`
	Bytes   []Byte   `json:"bytes"`
	N       int      `json:"n,string"`
	Rules   []Rule   `json:"rules"`
}

// Child contributes fields only when embedded by a non-nil pointer.
type Child struct {
	Promoted int `json:"promoted"`
}

// Box introduces a definition name requiring fragment escaping.
type Box[T any] struct {
	Data T `json:"data"`
}

// Byte has a distinct Go identity but retains byte-slice encoding.
type Byte uint8

// Rule represents mutually exclusive profile actions.
type Rule struct {
	Remove  []string `json:"remove,omitempty" jsonschema:"oneof_required=remove,minLength=1,example=field"`
	Encrypt []string `json:"encrypt,omitempty" jsonschema:"oneof_required=encrypt,example=data"`
}
