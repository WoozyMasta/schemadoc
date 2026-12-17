// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package collisionroot

import (
	a "github.com/acme/a/common"
	b "github.com/acme/b/common"
)

// Config includes distinct external types with identical package-base names.
type Config struct {
	First  *a.Config  `json:"first"`  // Uses a pointer to the first external type.
	Second b.Config   `json:"second"` // Uses a different external type with the same name.
	Again  []a.Config `json:"again"`  // Reuses the first external definition.
	Local  Local      `json:"local"`  // Retains a target-package definition name.
}

// Local is a target-package type whose name is stable in both modes.
type Local struct {
	Value bool `json:"value"` // Identifies the local definition.
}

// Single includes only one external package and has no default naming collision.
type Single struct {
	First a.Config `json:"first"` // Keeps the existing common_Config definition name.
}

// Box qualifies its argument independently of the declaring package.
type Box[T any] struct {
	Value T // Concrete payload.
}

// Instances uses two argument types with the same package and type names.
type Instances struct {
	First  Box[a.Config] `json:"first"`  // First package.
	Second Box[b.Config] `json:"second"` // Second package.
}
