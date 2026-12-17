// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package reflectschema_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/woozymasta/schemadoc"
	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/reflectschema"
	"github.com/woozymasta/schemadoc/schema"
	"github.com/woozymasta/schemadoc/testdata/wire"
)

// recursive describes a self-referencing runtime model.
type recursive struct {
	// Next links to another node when present.
	Next *recursive `json:"next,omitempty"`

	// Number is encoded as a quoted decimal.
	Number uint8 `json:"number,string" jsonschema:"default=255"`
}

// coordinates declares its exact wire dimensions through a model method.
type coordinates struct {
	// Points has variable dimensions until the property override is enabled.
	Points [][]float64 `json:"points"`
}

// JSONSchemaProperty supplies fixed-length coordinates for schema consumers.
func (*coordinates) JSONSchemaProperty(name string) any {
	if name == "points" {
		return [][2]float64(nil)
	}

	return nil
}

// ExampleReflect shows generation without the Go toolchain.
func ExampleReflect() {
	type Config struct {
		Port uint16 `json:"port" jsonschema:"default=8080"`
	}

	doc, err := reflectschema.Reflect(Config{})
	if err != nil {
		panic(err)
	}

	port, _ := doc.Property("port")
	fmt.Println(port.Type, string(port.Default))

	// Output: integer 8080
}

// TestReflectionGraph checks recursion, pointer policy and example decoding.
func TestReflectionGraph(t *testing.T) {
	t.Parallel()

	r := reflectschema.Reflector{
		Options: goschema.Options{
			Policy: goschema.Policy{
				NullablePointers: true,
				ExpandRoot:       true,
			},
		},
	}

	doc, err := r.Reflect((*recursive)(nil))
	if err != nil {
		t.Fatal(err)
	}

	next, ok := doc.Property("next")
	if !ok || len(next.AnyOf) != 2 || next.AnyOf[0].Ref != doc.Ref || doc.Ref == "" {
		t.Fatalf("recursive pointer: %+v", next)
	}

	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}

	sample, err := schemadoc.GenerateExample(data, schemadoc.ExampleOptions{Mode: schemadoc.ExampleModeRequired})
	if err != nil {
		t.Fatal(err)
	}

	var model recursive

	if err := json.Unmarshal(sample, &model); err != nil || model.Number != 255 {
		t.Fatalf("%v: %s", err, sample)
	}
}

// TestReflectorOptions exercises type mapping, field naming and checked extensions.
func TestReflectorOptions(t *testing.T) {
	t.Parallel()

	type external struct{ Data string }

	type child struct{ X int }

	type model struct {
		ID     external
		Nested child `json:"child" jsonschema:"required"`
	}

	r := reflectschema.Reflector{
		Mapper: func(typ reflect.Type) (*schema.Document, error) {
			if typ == reflect.TypeFor[external]() {
				return &schema.Document{Type: "string"}, nil
			}

			return nil, nil
		},
		Options: goschema.Options{
			Policy: goschema.Policy{
				ExpandRoot:                true,
				Anonymous:                 true,
				RequiredFromTags:          true,
				AllowAdditionalProperties: true,
				NameField:                 strings.ToLower,
				NameType: func(_, proposed string) string {
					return "Custom" + proposed
				},
				Extend: func(name string, node *schema.Document) error {
					node.Title = name

					return nil
				},
			},
		},
	}

	doc, err := r.Reflect(model{})
	if err != nil {
		t.Fatal(err)
	}

	if doc.ID != "" ||
		doc.Title != "model" ||
		doc.Properties["id"].Type != "string" ||
		doc.Properties["child"].Ref != "#/$defs/Customchild" ||
		!reflect.DeepEqual(doc.Required, []string{"child"}) ||
		!*doc.AdditionalProperties.Boolean {
		t.Fatalf("unexpected document: %+v", doc)
	}

	r.Options.Policy.Extend = func(_ string, d *schema.Document) error {
		d.Type = "unknown"

		return nil
	}

	if _, err := r.Reflect(model{}); err == nil {
		t.Fatal("invalid extension accepted")
	}
}

// TestRuntimeOverrides ensures model code runs only with explicit opt-in.
func TestRuntimeOverrides(t *testing.T) {
	t.Parallel()

	for _, enabled := range []bool{false, true} {
		r := reflectschema.Reflector{UsePropertyMethods: enabled}

		doc, err := r.Reflect(coordinates{})
		if err != nil {
			t.Fatal(err)
		}

		points, ok := doc.Property("points")
		if !ok ||
			(points.Items.MaxItems != nil) != enabled ||
			(enabled && *points.Items.MaxItems != 2) {
			t.Fatalf("unexpected override with enabled=%t", enabled)
		}
	}
}

// TestReflectionInputs rejects unsupported types and honors cancellation.
func TestReflectionInputs(t *testing.T) {
	t.Parallel()

	for _, value := range []any{nil, make(chan int), struct{ Bad func() }{}} {
		if _, err := reflectschema.Reflect(value); err == nil {
			t.Fatalf("accepted %T", value)
		}
	}

	for _, value := range []any{
		42,
		struct{ OK bool }{},
		wire.Box[int]{},
		[2]string{},
		map[string]bool{},
		[]byte{},
	} {
		if _, err := reflectschema.Reflect(value); err != nil {
			t.Fatalf("%T: %v", value, err)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := new(reflectschema.Reflector).FromType(ctx, reflect.TypeFor[recursive]())
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// BenchmarkReflection measures the full runtime generation and validation path.
func BenchmarkReflection(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		if _, err := reflectschema.FromType(reflect.TypeFor[wire.Config]()); err != nil {
			b.Fatal(err)
		}
	}
}

// TestFieldError checks that reflection reports structured tag diagnostics.
func TestFieldError(t *testing.T) {
	t.Parallel()

	type Config struct {
		Count int `jsonschema:"minimum=invalid"`
	}

	r := reflectschema.Reflector{Options: goschema.Options{Tags: goschema.TagsCompact}}
	_, err := r.Reflect(Config{})

	var field *goschema.FieldError

	if !errors.As(err, &field) || field.Code != goschema.CodeInvalidTag ||
		!errors.Is(err, goschema.ErrInvalidFieldTag) {
		t.Fatalf("unexpected field diagnostic: %v", err)
	}
}
