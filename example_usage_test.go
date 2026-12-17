// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc_test

import (
	"errors"
	"fmt"
	"strings"

	"github.com/woozymasta/schemadoc"
)

// ExampleExampleError identifies a generation failure without parsing its message.
func ExampleExampleError() {
	_, err := schemadoc.GenerateExample([]byte("false"), schemadoc.ExampleOptions{})

	var detail *schemadoc.ExampleError

	if errors.As(err, &detail) && detail.Code == schemadoc.ExampleUnsatisfiable {
		fmt.Println(detail.Code, detail.Path)
	}

	// Output: unsatisfiable #
}

// ExampleRender renders an in-memory schema.
func ExampleRender() {
	schema := []byte(`{"type":"object","properties":{"name":{"type":"string"}}}`)

	document, err := schemadoc.Render(schema, schemadoc.Options{
		Title:        "Config Reference",
		TemplateName: "list",
		WrapWidth:    100,
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(strings.Contains(document, "# Config Reference"))

	// Output: true
}

// ExampleRenderFile renders documentation from a schema file.
func ExampleRenderFile() {
	document, err := schemadoc.RenderFile("testdata/generated/app.schema.json", schemadoc.Options{
		Title:        "Config Reference",
		TemplateName: "table",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(strings.Contains(document, "# Config Reference"))

	// Output: true
}

// ExampleBuiltinTemplate retrieves a bundled template by name.
func ExampleBuiltinTemplate() {
	template, err := schemadoc.BuiltinTemplate("list")
	if err != nil {
		panic(err)
	}

	fmt.Println(len(template) > 0)

	// Output: true
}

// ExampleBuiltinTemplateNames lists the available bundled templates.
func ExampleBuiltinTemplateNames() {
	fmt.Println(strings.Join(schemadoc.BuiltinTemplateNames(), ", "))

	// Output: html, list, table
}

// ExampleDetectDraft identifies a schema dialect.
func ExampleDetectDraft() {
	info := schemadoc.DetectDraft("https://json-schema.org/draft/2020-12/schema")
	fmt.Printf("draft=%s supported=%v\n", info.Canonical, info.Supported)

	// Output: draft=2020-12 supported=true
}

// ExampleGenerateExample generates a JSON payload from schema constraints.
func ExampleGenerateExample() {
	schema := []byte(
		`{"type":"object","required":["name"],"properties":{"name":{"type":"string","default":"demo"}}}`,
	)

	payload, err := schemadoc.GenerateExample(schema, schemadoc.ExampleOptions{Mode: schemadoc.ExampleModeRequired})
	if err != nil {
		panic(err)
	}

	fmt.Println(string(payload))

	// Output:
	// {
	//   "name": "demo"
	// }
}

// ExampleRender_embeddedExample includes a generated payload in documentation.
func ExampleRender_embeddedExample() {
	schema := []byte(
		`{"type":"object","required":["name"],"properties":{"name":{"type":"string","default":"demo"}}}`,
	)

	document, err := schemadoc.Render(schema, schemadoc.Options{
		TemplateName: "list",
		Example: &schemadoc.ExampleOptions{
			Mode:   schemadoc.ExampleModeRequired,
			Format: schemadoc.ExampleFormatYAML,
		},
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(strings.Contains(document, "name: demo"))

	// Output: true
}

// ExampleRender_html selects the HTML renderer.
func ExampleRender_html() {
	schema := []byte(`{"type":"object","properties":{"name":{"type":"string"}}}`)

	document, err := schemadoc.Render(schema, schemadoc.Options{
		Title:        "Config Reference",
		TemplateName: "html",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(strings.Contains(document, "<h1>Config Reference</h1>"))

	// Output: true
}
