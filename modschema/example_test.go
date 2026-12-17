// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/modschema"
)

// ExampleGenerate generates a schema from a local module.
func ExampleGenerate() {
	schema, source, err := modschema.Generate(context.Background(), modschema.Source{
		Module:  "testdata/comments",
		Options: goschema.Options{Type: "Config"},
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(source)
	fmt.Println(json.Valid(schema))

	// Output:
	// module:example.com/comments.Config
	// true
}

// ExampleGenerator_Generate reuses a checked package across requests.
func ExampleGenerator_Generate() {
	generator := new(modschema.Generator)

	for _, comments := range []modschema.CommentMode{modschema.CommentModeRaw, modschema.CommentModePlain} {
		schema, _, err := generator.Generate(context.Background(), modschema.Source{
			Module:   "testdata/comments",
			Comments: comments,
			Options:  goschema.Options{Type: "Config"},
		})
		if err != nil {
			panic(err)
		}

		fmt.Printf("%s: %v\n", comments, json.Valid(schema))
	}

	// Output:
	// raw: true
	// plain: true
}

// ExampleGenerate_cancel cancels a request before loading source.
func ExampleGenerate_cancel() {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := modschema.Generate(ctx, modschema.Source{
		Module:  ".",
		Options: goschema.Options{Type: "Config"},
	})
	fmt.Println(errors.Is(err, context.Canceled))

	// Output: true
}
