// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"go/types"
	"regexp"
	"strconv"
	"testing"
)

// TestIntegerPatterns checks decimal carry boundaries and full-width integer extremes.
func TestIntegerPatterns(t *testing.T) {
	t.Parallel()

	for _, kind := range []types.BasicKind{
		types.Int8, types.Uint8, types.Int16, types.Uint16,
		types.Int32, types.Uint32, types.Int64, types.Uint64,
	} {
		basic := types.Typ[kind]
		bounds := integerShape(basic)
		pattern := regexp.MustCompile(integerPattern(bounds, false))
		bits := int(types.SizesFor("gc", "amd64").Sizeof(basic)) * 8

		var err error

		for _, text := range []string{
			"-9223372036854775809", "-9223372036854775808",
			"-129", "-128",
			"-1", "0",
			"127", "128", "255", "256",
			"32767", "32768", "65535", "65536",
			"2147483648", "4294967296",
			"9223372036854775807", "9223372036854775808",
			"18446744073709551615", "18446744073709551616",
		} {
			if basic.Info()&types.IsUnsigned != 0 {
				_, err = strconv.ParseUint(text, 10, bits)
			} else {
				_, err = strconv.ParseInt(text, 10, bits)
			}

			if pattern.MatchString(text) != (err == nil) {
				t.Errorf("%s: %s (%v)", basic, text, err)
			}
		}
	}
}
