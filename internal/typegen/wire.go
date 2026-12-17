// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/types"
	"math/big"
	"strings"
)

// wireType finds an explicit representation without invoking user code.
func (b *builder) wireType(t types.Type) (schema, error) {
	if len(b.options.WireTypes) == 0 && b.options.Policy.MapType == nil {
		return nil, nil
	}

	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil, nil
	}

	key := types.TypeString(named, nil)
	if raw, found := b.options.WireTypes[key]; found {
		b.wires[key] = true

		return decodeWire(raw)
	}

	if mapper := b.options.Policy.MapType; mapper != nil {
		doc, err := mapper(key)
		if err != nil || doc == nil {
			return nil, err
		}

		raw, err := json.Marshal(doc)
		if err != nil {
			return nil, err
		}

		return decodeWire(raw)
	}

	return nil, nil
}

// decodeWire copies the caller's schema and preserves exact numbers.
func decodeWire(raw json.RawMessage) (schema, error) {
	var value schema

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	if !json.Valid(raw) || decoder.Decode(&value) != nil || value == nil {
		return nil, errors.New("wire type must be a JSON Schema object")
	}

	// Decode nested item schemas consistently without retyping literal data.
	for node := value; node != nil; {
		child, _ := node["items"].(map[string]any)
		if child == nil {
			break
		}

		node["items"] = schema(child)
		node = child
	}

	return value, nil
}

// byteElement mirrors encoding/json's base64 special case for byte slices.
func byteElement(t types.Type) bool {
	basic, ok := t.Underlying().(*types.Basic)
	if !ok || basic.Kind() != types.Uint8 {
		return false
	}

	for _, method := range []string{"MarshalJSON", "MarshalText"} {
		if obj, _, _ := types.LookupFieldOrMethod(
			types.NewPointer(t), false, nil, method,
		); obj != nil {
			return false
		}
	}

	return true
}

// integerShape constrains fixed-width types without depending on the host word size.
func integerShape(t *types.Basic) schema {
	out := schema{"type": "integer"}
	unsigned := t.Info()&types.IsUnsigned != 0

	if unsigned {
		out["minimum"] = 0
	}

	switch t.Kind() {
	case types.Int, types.Uint, types.Uintptr:
		return out
	}

	var bits uint

	switch t.Kind() {
	case types.Int8, types.Uint8:
		bits = 8

	case types.Int16, types.Uint16:
		bits = 16

	case types.Int32, types.Uint32:
		bits = 32

	case types.Int64, types.Uint64:
		bits = 64

	default:
		return out
	}

	if !unsigned {
		bits--
	}

	limit := new(big.Int).Lsh(big.NewInt(1), bits)
	if !unsigned {
		out["minimum"] = json.Number("-" + limit.String())
	}

	out["maximum"] = json.Number(limit.Sub(limit, big.NewInt(1)).String())

	return out
}

// integerPattern encodes fixed-width bounds for quoted numbers and map keys.
func integerPattern(bounds schema, mapKey bool) string {
	unsigned := bounds["minimum"] == 0
	if bounds["maximum"] == nil {
		if unsigned {
			return "^[0-9]+$"
		}

		return "^-?[0-9]+$"
	}

	padding := ""
	if mapKey {
		padding = "0*"
	}

	positive := padding + decimalRange(fmt.Sprint(bounds["maximum"]))
	if unsigned {
		return "^" + positive + "$"
	}

	negative := padding + decimalRange(strings.TrimPrefix(fmt.Sprint(bounds["minimum"]), "-"))

	return "^(" + positive + "|-" + negative + ")$"
}

// decimalRange matches canonical nonnegative decimals up to a Go integer limit.
func decimalRange(limit string) string {
	// Shorter numbers fit. At equal width the first differing digit must be smaller.
	choices := []string{"0", fmt.Sprintf("[1-9][0-9]{0,%d}", len(limit)-2), limit}
	for i := range len(limit) {
		low := byte('0')
		if i == 0 {
			low = '1'
		}

		if limit[i] <= low {
			continue
		}

		part := fmt.Sprintf("%s[%c-%c]", limit[:i], low, limit[i]-1)
		if digits := len(limit) - i - 1; digits > 0 {
			part += fmt.Sprintf("[0-9]{%d}", digits)
		}

		choices = append(choices, part)
	}

	return "(" + strings.Join(choices, "|") + ")"
}

// quotedScalar describes JSON tokens carried inside a string by the string option.
func quotedScalar(value schema) {
	var pattern, sample string

	switch value["type"] {
	case "number":
		pattern, sample = `^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`, "0"

	case "integer":
		pattern, sample = `^-?(0|[1-9][0-9]*)$`, "0"
		if value["maximum"] != nil {
			pattern = integerPattern(value, false)
		} else if value["minimum"] == 0 {
			pattern = `^(0|[1-9][0-9]*)$`
		}

	case "boolean":
		pattern, sample = "^(true|false)$", "false"

	case "string":
		if value["format"] != nil || value["contentEncoding"] != nil {
			return
		}

		pattern, sample = `^"([^"\\\x00-\x1f]|\\(["\\/bfnrt]|u[0-9a-fA-F]{4}))*"$`, `""`

	default:
		return
	}

	delete(value, "minimum")
	delete(value, "maximum")

	value["type"] = "string"
	value["pattern"] = pattern
	value["examples"] = []any{sample}
}
