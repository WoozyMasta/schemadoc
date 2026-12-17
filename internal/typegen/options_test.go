// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import "testing"

// TestValidateRootID checks absolute URI and fragment rules.
func TestValidateRootID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		rootID  string
		wantErr bool
	}{
		{
			name:   "empty",
			rootID: "",
		},
		{
			name:   "absolute uri",
			rootID: "https://example.com/schema.json",
		},
		{
			name:   "urn",
			rootID: "urn:example:schema",
		},
		{
			name:    "relative uri",
			rootID:  "schema.json",
			wantErr: true,
		},
		{
			name:    "fragment",
			rootID:  "https://example.com/schema.json#root",
			wantErr: true,
		},
		{
			name:    "empty fragment",
			rootID:  "https://example.com/schema.json#",
			wantErr: true,
		},
		{
			name:    "invalid uri",
			rootID:  "https://example.com/schema with spaces.json",
			wantErr: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := validateRootID(testCase.rootID)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("validateRootID(%q) error = %v, wantErr=%t", testCase.rootID, err, testCase.wantErr)
			}
		})
	}
}
