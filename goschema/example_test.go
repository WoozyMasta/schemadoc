// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package goschema_test

import (
	"fmt"
	"strings"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/reflectschema"
)

// ExamplePolicy customizes names without overriding explicit JSON tags.
func ExamplePolicy() {
	type Config struct {
		Port int
		Host string `json:"host_name"`
	}

	r := reflectschema.Reflector{
		Options: goschema.Options{
			Policy: goschema.Policy{NameField: strings.ToLower},
		},
	}

	doc, err := r.Reflect(Config{})
	if err != nil {
		panic(err)
	}

	_, port := doc.Property("port")
	_, host := doc.Property("host_name")
	fmt.Println(port, host)

	// Output: true true
}
