// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/internal/pointer"
)

// schema is a Draft 2020-12 keyword object. JSON numbers retain their original precision.
type schema map[string]any

// builder owns graph traversal state for one root and one set of naming options.
type builder struct {
	ctx           context.Context       // Request cancellation.
	source        *Source               // Immutable checked package.
	options       *goschema.Options     // Normalized generation options.
	positions     map[string]token.Pos  // Go declarations indexed by schema fragment.
	used          map[string]bool       // External sample sets applied to this graph.
	wires         map[string]bool       // Wire overrides consumed by this graph.
	defs          map[string]schema     // Definitions shared by references.
	owners        map[string]types.Type // Collision checks and recursive type identity.
	recursiveRoot bool                  // A nested field links back to the root.
}

// property describes a field after applying JSON embedding and naming rules.
type property struct {
	keyword  string            // Current tag for source diagnostics.
	parent   schema            // Owner of grouped presence constraints.
	defs     map[string]schema // Definition shapes used by field-local constraints.
	field    *types.Var        // Field declaration.
	tag      reflect.StructTag // Original field tags.
	name     string            // Serialized name.
	depth    int               // Number of anonymous parents.
	tagged   bool              // Explicit JSON name wins a tie at the same depth.
	optional bool              // Key may be omitted.
	nullable bool              // Pointer policy before explicit field overrides.
}

// BuildSchema creates independent definitions for each request.
func BuildSchema(ctx context.Context, src *Source, options *goschema.Options) ([]byte, error) {
	obj, ok := src.pkg.Scope().Lookup(options.Type).(*types.TypeName)
	if !ok {
		return nil, fmt.Errorf("type %q not found in %s", options.Type, src.pkg.Path())
	}

	return buildType(ctx, src, options, obj)
}

// buildType is the common entry point for source and reflection frontends.
func buildType(ctx context.Context, src *Source, options *goschema.Options, obj *types.TypeName) ([]byte, error) {
	b := builder{
		ctx:       ctx,
		source:    src,
		options:   options,
		defs:      make(map[string]schema),
		used:      make(map[string]bool),
		wires:     make(map[string]bool),
		positions: make(map[string]token.Pos),
		owners:    make(map[string]types.Type),
	}
	typ := types.Unalias(obj.Type())

	if named, ok := typ.(*types.Named); ok &&
		named.TypeParams().Len() > 0 &&
		named.TypeArgs().Len() == 0 {
		return nil, fmt.Errorf("generic root %s needs a concrete instantiation", obj.Name())
	}

	root, err := b.define(options.Type, typ, obj.Pos())
	if err != nil {
		return nil, err
	}

	for _, key := range slices.Sorted(maps.Keys(options.Examples)) {
		if !b.used[key] {
			return nil, fmt.Errorf("unknown example target %q", key)
		}
	}

	if options.Policy.StrictWireTypes {
		for _, key := range slices.Sorted(maps.Keys(options.WireTypes)) {
			if !b.wires[key] {
				return nil, fmt.Errorf("unused wire type %q", key)
			}
		}
	}

	if options.Policy.ExpandRoot && !b.recursiveRoot {
		root = b.defs[options.Type]
		delete(b.defs, options.Type)
	}

	id := options.RootID
	if id == "" && !options.Policy.Anonymous {
		slug := rootSlug(options.Type)
		scope := src.pkg.Scope()

		for _, name := range scope.Names() {
			if _, ok := scope.Lookup(name).(*types.TypeName); ok &&
				name != options.Type &&
				rootSlug(name) == slug {
				slug += "/" + options.Type

				break
			}
		}

		id = "https://" + src.pkg.Path() + "/" + slug
	}

	root["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	if id != "" {
		root["$id"] = id
	}

	root["$defs"] = b.defs

	var data bytes.Buffer

	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	if err := enc.Encode(root); err != nil {
		return nil, fmt.Errorf("encode schema: %w", err)
	}

	if err := b.validateSchema(data.Bytes()); err != nil {
		return nil, err
	}

	return data.Bytes(), nil
}

// rootSlug splits words while keeping acronym runs together.
func rootSlug(name string) string {
	var out strings.Builder

	letters := []rune(name)

	for i, c := range letters {
		if i > 0 &&
			unicode.IsUpper(c) &&
			(!unicode.IsUpper(letters[i-1]) || i+1 < len(letters) && unicode.IsLower(letters[i+1])) {
			out.WriteByte('-')
		}

		out.WriteRune(unicode.ToLower(c))
	}

	return out.String()
}

// description applies the selected comment mode without changing explicit tags.
func (b *builder) description(pos token.Pos) string {
	text := b.source.comments[pos]
	if b.source.PlainComments {
		return normalizeGoDocComment(text)
	}

	return text
}

// define registers a type before visiting its children so recursive references terminate.
func (b *builder) define(name string, t types.Type, pos token.Pos) (schema, error) {
	ref := schema{"$ref": pointer.Reference("$defs", name)}

	if prior, ok := b.owners[name]; ok {
		if name == b.options.Type {
			b.recursiveRoot = true
		}

		if !types.Identical(prior, t) {
			return nil, fmt.Errorf(
				"definition name collision %q between %s and %s: use --type-namer full or rename a type",
				name,
				prior,
				t,
			)
		}

		return ref, nil
	}

	b.owners[name] = t

	var (
		value schema
		err   error
	)

	if name == b.options.Type && !isSpecial(t) {
		value, err = b.wireType(t)
		if err != nil {
			return nil, err
		}
	}

	if value == nil {
		if st, ok := t.Underlying().(*types.Struct); ok && !isSpecial(t) {
			named, _ := t.(*types.Named)
			value, err = b.object(st, named, name)
		} else if isSpecial(t) {
			value, err = b.shape(t)
		} else {
			value, err = b.shape(t.Underlying())
		}
	}

	if err != nil {
		return nil, err
	}

	if text := b.description(pos); text != "" {
		value["description"] = text
	}

	if extend := b.options.Policy.Extend; extend != nil {
		value, err = extendDefinition(name, value, extend)
		if err != nil {
			return nil, fmt.Errorf("extend definition %q: %w", name, err)
		}
	}

	b.defs[name] = value

	return ref, nil
}

// isSpecial identifies standard types whose wire representation differs from their structure.
func isSpecial(t types.Type) bool {
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}

	switch named.Obj().Pkg().Path() + "." + named.Obj().Name() {
	case "time.Time",
		"net.IP",
		"encoding/json.RawMessage",
		"encoding/json/jsontext.Value",
		"encoding/json.Number":
		return true

	default:
		return false
	}
}

// shape maps a Go type to its JSON representation.
func (b *builder) shape(t types.Type) (schema, error) {
	if err := b.ctx.Err(); err != nil {
		return nil, err
	}

	switch v := types.Unalias(t).(type) {
	case *types.Pointer:
		return b.shape(v.Elem())

	case *types.Named:
		if mapped, err := b.wireType(v); err != nil || mapped != nil {
			return mapped, err
		}

		if isSpecial(v) {
			switch v.Obj().Name() {
			case "Time":
				return schema{"type": "string", "format": "date-time"}, nil

			case "IP":
				return schema{
					"anyOf": []schema{
						{"type": "string", "format": "ipv4"},
						{"type": "string", "format": "ipv6"},
					},
				}, nil

			case "Number":
				return schema{"type": "number"}, nil

			default:
				return schema{}, nil
			}
		}

		switch v.Underlying().(type) {
		case *types.Basic, *types.Interface:
			return b.shape(v.Underlying())
		}

		name := b.definitionName(v)
		if rename := b.options.Policy.NameType; rename != nil &&
			!types.Identical(v, b.owners[b.options.Type]) {
			name = rename(types.TypeString(v, nil), name)
			if name == "" {
				return nil, fmt.Errorf("empty definition name for %s", v)
			}
		}

		return b.define(name, v, v.Obj().Pos())

	case *types.Basic:
		switch {
		case v.Info()&types.IsBoolean != 0:
			return schema{"type": "boolean"}, nil

		case v.Info()&types.IsString != 0:
			return schema{"type": "string"}, nil

		case v.Info()&types.IsInteger != 0:
			return integerShape(v), nil

		case v.Info()&types.IsFloat != 0:
			return schema{"type": "number"}, nil
		}

	case *types.Interface:
		return schema{}, nil

	case *types.Struct:
		return b.object(v, nil, "")

	case *types.Map:
		key, ok := v.Key().Underlying().(*types.Basic)
		if !ok || key.Info()&(types.IsString|types.IsInteger) == 0 {
			return nil, fmt.Errorf("unsupported JSON map key %s", v.Key())
		}

		item, err := b.shape(v.Elem())
		if err != nil {
			return nil, err
		}

		if key.Info()&types.IsInteger != 0 {
			pattern := integerPattern(integerShape(key), true)

			return schema{
				"type":                 "object",
				"patternProperties":    schema{pattern: item},
				"additionalProperties": false,
			}, nil
		}

		if len(item) == 0 {
			return schema{"type": "object"}, nil
		}

		return schema{
			"type":                 "object",
			"additionalProperties": item,
		}, nil

	case *types.Slice:
		if byteElement(v.Elem()) {
			return schema{
				"type":            "string",
				"contentEncoding": "base64",
			}, nil
		}

		item, err := b.shape(v.Elem())
		if err != nil {
			return nil, err
		}

		return schema{"type": "array", "items": item}, nil

	case *types.Array:
		item, err := b.shape(v.Elem())
		if err != nil {
			return nil, err
		}

		return schema{
			"type":     "array",
			"items":    item,
			"minItems": v.Len(),
			"maxItems": v.Len(),
		}, nil
	}

	return nil, fmt.Errorf("unsupported Go type %s", t)
}

// object applies declarations and field metadata after resolving promoted names.
func (b *builder) object(st *types.Struct, named *types.Named, definition string) (schema, error) {
	overrides, err := b.propertyOverrides(named)
	if err != nil {
		return nil, err
	}

	properties := make(map[string]schema)
	result := schema{
		"type":                 "object",
		"additionalProperties": b.options.Policy.AllowAdditionalProperties,
		"properties":           properties,
	}

	var required []string

	fields, err := b.properties(st)
	if err != nil {
		return nil, err
	}

	for i := range fields {
		p := &fields[i]
		typ := p.field.Type()

		if override := overrides[p.name]; override != nil {
			typ = override

			delete(overrides, p.name)
		}

		if override := b.options.Policy.PropertyType; override != nil && named != nil {
			replacement, err := override(named, p.name)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", definition, p.name, err)
			}

			if replacement != nil {
				typ = replacement
			}
		}

		value, err := b.shape(typ)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", b.source.fset.Position(p.field.Pos()), p.name, err)
		}

		if text := b.description(p.field.Pos()); text != "" {
			value["description"] = text
		}

		// A zero url.URL emits "User":null even when all other fields are populated.
		if named != nil &&
			named.Obj().Pkg() != nil &&
			named.Obj().Pkg().Path() == "net/url" &&
			named.Obj().Name() == "URL" &&
			p.name == "User" {
			value = schema{
				"anyOf": []schema{
					value,
					{"type": "null"},
				},
			}
		}

		p.parent = result
		p.defs = b.defs
		p.optional = p.optional || b.options.Policy.RequiredFromTags
		_, pointerField := types.Unalias(p.field.Type()).(*types.Pointer)
		p.nullable = pointerField && b.options.Policy.NullablePointers

		path := pointer.Reference("$defs", definition, "properties", p.name)
		b.positions[path] = p.field.Pos()

		if err := applyTags(value, p, b.options.Tags); err != nil {
			return nil, &goschema.FieldError{
				Code:       goschema.CodeInvalidTag,
				Path:       path,
				Keyword:    p.keyword,
				Position:   b.source.fset.Position(p.field.Pos()),
				Definition: definition,
				Property:   p.name,
				Err:        err,
			}
		}

		key := definition + "." + p.name
		if samples, found := b.options.Examples[key]; found && definition != "" {
			if len(samples) == 0 {
				return nil, fmt.Errorf("%s: empty example list", key)
			}

			value["examples"] = samples
			b.used[key] = true
		}

		properties[p.name] = value
		if !p.optional {
			required = append(required, p.name)
		}
	}

	if len(required) != 0 {
		result["required"] = required
	}

	if len(overrides) > 0 {
		return nil, fmt.Errorf("%s: JSONSchemaProperty references an unknown property", named)
	}

	return result, nil
}

// properties resolves embedded fields by depth and explicit JSON names.
// A path-local recursion guard permits the same embedded type in distinct branches.
func (b *builder) properties(st *types.Struct) ([]property, error) {
	var candidates []property

	active := make(map[*types.Struct]bool)

	var collect func(*types.Struct, int, bool)

	collect = func(current *types.Struct, depth int, optional bool) {
		if active[current] {
			return
		}

		active[current] = true

		defer delete(active, current)

		for i := 0; i < current.NumFields(); i++ {
			field := current.Field(i)
			tag := reflect.StructTag(current.Tag(i))
			raw := tag.Get("json")

			if raw == "-" || b.options.Tags == goschema.TagsCompact && tag.Get("jsonschema") == "-" {
				continue
			}

			name, opts, _ := strings.Cut(raw, ",")
			if strings.ContainsFunc(name, func(r rune) bool {
				return !unicode.IsLetter(r) &&
					!unicode.IsDigit(r) &&
					!strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r)
			}) {
				name = ""
			}

			tagged := name != ""

			embeddedStruct := false

			if field.Embedded() {
				t := types.Unalias(field.Type())
				if ptr, ok := t.(*types.Pointer); ok {
					t = ptr.Elem()
				}

				inner, ok := t.Underlying().(*types.Struct)
				embeddedStruct = ok

				if ok && !tagged {
					_, indirect := types.Unalias(field.Type()).(*types.Pointer)
					collect(inner, depth+1, optional || indirect)

					continue
				}
			}

			if !field.Exported() && !embeddedStruct {
				continue
			}

			if name == "" {
				name = fieldName(field.Name(), b.options.KeyNamer)
				if rename := b.options.Policy.NameField; rename != nil {
					name = rename(field.Name())
				}
			}

			flags := strings.Split(opts, ",")
			candidates = append(
				candidates,
				property{
					field:  field,
					name:   name,
					tag:    tag,
					depth:  depth,
					tagged: tagged,
					optional: optional ||
						slices.Contains(flags, "omitempty") ||
						slices.Contains(flags, "omitzero"),
				},
			)
		}
	}
	collect(st, 0, false)

	best := make(map[string]int)
	tied := make(map[string]bool)

	for i, p := range candidates {
		if p.name == "" {
			return nil, fmt.Errorf("empty JSON name for field %s", p.field.Name())
		}

		j, found := best[p.name]
		prev := candidates[j]

		if found &&
			p.depth == prev.depth &&
			p.field.Name() != prev.field.Name() &&
			(!p.tagged || !prev.tagged) &&
			(b.options.Policy.NameField != nil || b.options.KeyNamer != "none") {
			return nil, fmt.Errorf(
				"JSON name collision %q between %s and %s",
				p.name,
				prev.field.Name(),
				p.field.Name(),
			)
		}

		if !found ||
			p.depth < prev.depth ||
			(p.depth == prev.depth && p.tagged && !prev.tagged) {
			best[p.name] = i
			tied[p.name] = false
		} else if p.depth == prev.depth && p.tagged == prev.tagged {
			tied[p.name] = true
		}
	}

	fields := candidates[:0]
	for i, p := range candidates {
		if !tied[p.name] && best[p.name] == i {
			fields = append(fields, p)
		}
	}

	return fields, nil
}
