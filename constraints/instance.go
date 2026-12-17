// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package constraints

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
)

// checkInstance rejects invalid Go values before the schema engine
// can skip a branch or attempt rational arithmetic on a non-finite number.
func checkInstance(value any, depth int, decoded bool) error {
	// Match encoding/json's container nesting limit and bound cyclic input.
	const maxDepth = 10000

	switch x := value.(type) {
	case map[string]any:
		if depth >= maxDepth {
			return errors.New("object nesting exceeds JSON limit")
		}

		for _, child := range x {
			if err := checkInstance(child, depth+1, decoded); err != nil {
				return err
			}
		}

	case []any:
		if depth >= maxDepth {
			return errors.New("array nesting exceeds JSON limit")
		}

		for _, child := range x {
			if err := checkInstance(child, depth+1, decoded); err != nil {
				return err
			}
		}

	case nil, bool, string,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64:
		return nil

	case float32:
		return checkInstance(float64(x), depth, decoded)

	case float64:
		if math.IsInf(x, 0) || math.IsNaN(x) {
			return errors.New("non-finite number")
		}

	case json.Number:
		if !decoded {
			if x == "" {
				return errors.New("empty number literal")
			}

			if _, err := json.Marshal(x); err != nil {
				return errors.New("invalid number literal")
			}
		}

		// The engine compares numbers as rationals.
		// A syntactically valid exponent can exceed the conversion limit of math/big.
		if strings.ContainsAny(string(x), "eE") {
			if _, ok := new(big.Rat).SetString(string(x)); !ok {
				return errors.New("unsupported number exponent")
			}
		}

	default:
		return fmt.Errorf("unsupported value type %T", value)
	}

	return nil
}
