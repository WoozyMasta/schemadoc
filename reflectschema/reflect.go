// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package reflectschema derives schemas from runtime types without loading Go
// source. Model methods are disabled by default.
package reflectschema

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"path"
	"reflect"
	"strings"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/internal/typegen"
	"github.com/woozymasta/schemadoc/schema"
)

// Reflector configures reflection.
// Its zero value is ready for concurrent calls
// when supplied callbacks and option maps are also safe for concurrent use.
type Reflector struct {
	// Mapper supplies an object schema for a named type. Return nil to infer it.
	Mapper func(reflect.Type) (*schema.Document, error)

	// Options configures names, tags, examples and policy. Source selection is ignored.
	Options goschema.Options

	// UsePropertyMethods calls JSONSchemaProperty on a fresh zero receiver.
	// Enable only for trusted types whose methods support zero values.
	UsePropertyMethods bool
}

// propertyProvider overrides the wire representation of an individual property.
type propertyProvider interface {
	JSONSchemaProperty(string) any
}

// typeGraph interns package and type identities for a single reflection request.
type typeGraph struct {
	ctx       context.Context               // Caller cancellation.
	reflector *Reflector                    // Read-only settings.
	packages  map[string]*types.Package     // One identity per import path.
	named     map[reflect.Type]*types.Named // Includes partially built recursive nodes.
	wires     map[string]json.RawMessage    // Local copy including Mapper results.
	providers map[*types.Named]reflect.Type // Opt-in runtime overrides by owner.
}

// Reflect derives a schema from a value or typed nil pointer.
func Reflect(value any) (*schema.Document, error) {
	return FromType(reflect.TypeOf(value))
}

// FromType reflects a type using the default policy.
func FromType(t reflect.Type) (*schema.Document, error) {
	return new(Reflector).FromType(context.Background(), t)
}

// Reflect uses the configured reflector on the type of value.
func (r *Reflector) Reflect(value any) (*schema.Document, error) {
	return r.FromType(context.Background(), reflect.TypeOf(value))
}

// FromType converts type metadata only. It never reads field values.
func (r *Reflector) FromType(ctx context.Context, t reflect.Type) (*schema.Document, error) {
	if t == nil {
		return nil, errors.New("cannot reflect an untyped nil")
	}

	for t.Kind() == reflect.Pointer && t.Name() == "" {
		t = t.Elem()
	}

	g := typeGraph{
		ctx:       ctx,
		reflector: r,
		packages:  make(map[string]*types.Package),
		named:     make(map[reflect.Type]*types.Named),
		wires:     maps.Clone(r.Options.WireTypes),
	}

	if r.UsePropertyMethods {
		g.providers = make(map[*types.Named]reflect.Type)
		if g.wires == nil {
			g.wires = make(map[string]json.RawMessage)
		}
	}

	typ, err := g.convert(t)
	if err != nil {
		return nil, err
	}

	options := r.Options
	options.WireTypes = g.wires

	if r.UsePropertyMethods {
		options.Policy.PropertyType = g.propertyType
	}

	if options.Type == "" && strings.Contains(t.Name(), "[") {
		// Reflection exposes the instantiated name, which is not a Go identifier.
		options.Type, _, _ = strings.Cut(t.Name(), "[")
		options.Policy.Anonymous = true
	}

	return typegen.FromType(ctx, typ, options)
}

// propertyType gives caller-provided overrides priority over model methods.
func (g *typeGraph) propertyType(owner *types.Named, name string) (types.Type, error) {
	if override := g.reflector.Options.Policy.PropertyType; override != nil {
		t, err := override(owner, name)
		if err != nil || t != nil {
			return t, err
		}
	}

	if target := g.providers[owner]; target != nil {
		provider := reflect.New(target).Interface().(propertyProvider)
		if value := provider.JSONSchemaProperty(name); value != nil {
			return g.convert(reflect.TypeOf(value))
		}
	}

	return nil, nil
}

// convert registers a named shell before descending into recursive fields.
func (g *typeGraph) convert(t reflect.Type) (types.Type, error) {
	if err := g.ctx.Err(); err != nil {
		return nil, err
	}

	if t.PkgPath() == "" || t.Name() == "" {
		return g.underlying(t)
	}

	if named := g.named[t]; named != nil {
		return named, nil
	}

	pkg := g.packageFor(t.PkgPath())
	obj := types.NewTypeName(token.NoPos, pkg, t.Name(), nil)
	named := types.NewNamed(obj, nil, nil)
	g.named[t] = named

	if g.providers != nil &&
		t.Kind() == reflect.Struct &&
		reflect.PointerTo(t).Implements(reflect.TypeFor[propertyProvider]()) {
		g.providers[named] = t
	}

	key := types.TypeString(named, nil)

	if mapper := g.reflector.Mapper; mapper != nil && g.wires[key] == nil {
		doc, err := mapper(t)
		if err != nil {
			return nil, fmt.Errorf("map %s: %w", key, err)
		}

		if doc != nil {
			raw, err := json.Marshal(doc)
			if err != nil {
				return nil, err
			}

			if g.wires == nil {
				g.wires = make(map[string]json.RawMessage)
			}

			g.wires[key] = raw
		}
	}

	if g.wires[key] != nil {
		named.SetUnderlying(types.Typ[types.Invalid])

		return named, nil
	}

	underlying, err := g.underlying(t)
	if err != nil {
		return nil, err
	}

	named.SetUnderlying(underlying)

	return named, nil
}

// packageFor supplies stable identities for declared types and private fields.
func (g *typeGraph) packageFor(importPath string) *types.Package {
	if importPath == "" {
		return nil
	}

	if g.packages[importPath] == nil {
		g.packages[importPath] = types.NewPackage(importPath, path.Base(importPath))
	}

	return g.packages[importPath]
}

// underlying translates kinds into the checked-type representation used by the schema engine.
func (g *typeGraph) underlying(t reflect.Type) (types.Type, error) {
	switch t.Kind() {
	case reflect.Pointer, reflect.Array, reflect.Slice, reflect.Map:
		elem, err := g.convert(t.Elem())
		if err != nil {
			return nil, err
		}

		switch t.Kind() {
		case reflect.Pointer:
			return types.NewPointer(elem), nil

		case reflect.Array:
			return types.NewArray(elem, int64(t.Len())), nil

		case reflect.Map:
			key, err := g.convert(t.Key())
			if err != nil {
				return nil, err
			}

			return types.NewMap(key, elem), nil

		default:
			return types.NewSlice(elem), nil
		}

	case reflect.Interface:
		return types.NewInterfaceType(nil, nil).Complete(), nil

	case reflect.Struct:
		fields := make([]*types.Var, 0, t.NumField())
		tags := make([]string, 0, t.NumField())

		for f := range t.Fields() {
			if !f.IsExported() && !f.Anonymous || f.Tag.Get("json") == "-" {
				continue
			}

			ft, err := g.convert(f.Type)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.Name, err)
			}

			fields = append(fields, types.NewField(
				token.NoPos, g.packageFor(f.PkgPath), f.Name, ft, f.Anonymous,
			))
			tags = append(tags, string(f.Tag))
		}

		return types.NewStruct(fields, tags), nil

	default:
		if obj, ok := types.Universe.Lookup(t.Kind().String()).(*types.TypeName); ok {
			return obj.Type(), nil
		}

		// The field selection and wire mapping steps may still discard this type.
		return types.Typ[types.Invalid], nil
	}
}
