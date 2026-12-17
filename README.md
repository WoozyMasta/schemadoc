# schemadoc

`schemadoc` generates reference documentation
and example configurations from JSON Schema or Go types.
Use it to keep checked-in schemas, configuration samples,
and published references consistent with their source.

* Render Markdown (`list`, `table`) or HTML using built-in or custom templates.
* Generate JSON/YAML examples with all or only required properties;
  YAML can include schema-derived comments.
* Generate schemas from Go types and compose schemas from reusable fragments.
* Run these steps from one build config, then check the same artifacts in CI.
* Validate JSON in Go and report the path and keyword for each violation.

## Install

Requires Go 1.26 or newer.

### CLI

```bash
go install github.com/woozymasta/schemadoc/cmd/schemadoc@latest
```

From this checkout, use `go install ./cmd/schemadoc`.
Go source analysis requires `go` in `PATH` at runtime.

### Go module

```bash
go get github.com/woozymasta/schemadoc@latest
```

* [schemadoc][] generates reference docs and example configurations.
* [schema][] reads, edits and writes JSON Schema documents in JSON or YAML.
* [constraints][] validates data and reports each violation by path and keyword.
* [merge][] combines schemas and reusable fragments.
* [modschema][] generates schemas from Go source or type-checked Go types.
* [reflectschema][] generates schemas from runtime types without loading source.
* [goschema][] defines shared generation options and diagnostics.

## CLI quick start

Render an existing schema:

```bash
schemadoc schema2doc --template table schema.json reference.md
```

For project automation, describe inputs and outputs in `schemadoc.build.yaml`:

```bash
schemadoc build
schemadoc build --check
```

`--check` compares generated content with existing files without rewriting them.
The [CLI guide][] explains the pipeline, global defaults, and source selection.
See the generated [command reference][]
and [config reference][] for exact options.

## Go libraries

Use `constraints.Compile` once per schema,
then call `ValidateJSON` on JSON bytes or `Validate` on decoded values.
See the [validation example][].

## Go struct tags

Select one mode with `--tags`, `mod2schema.tags` or `goschema.Options.Tags`.
Standard `json` tags apply in every mode.

* `compact` (default) groups keywords in one tag, as in
  [invopop/jsonschema][] and [kaptinlin/jsonschema][]
  (`jsonschema:"minLength=2,maxLength=50"`).
* `separate` uses one tag per keyword, as in [swaggest/jsonschema-go][]
  (`minLength:"2" maxLength:"50"`).
* `description` treats the tag as plain text, as in [google/jsonschema-go][]
  (`jsonschema:"Display name."`).

See the [tag guide][] for supported keywords and migration notes.

## Generated output

One example schema is used to generate these artifacts:

* [JSON Schema][]
* [Markdown reference][]
* [HTML reference][] ([preview][])
* [YAML configuration][]

Property keyword `x-order` controls ordering in documentation and YAML examples.
For project-specific layouts, see the [custom template guide][].

## Constraints

* Rendering resolves local JSON Pointer references (`#/...`)
  without network access.
  Remote references and plain-name anchors are unsupported.
* Go source analysis supports `package main` and skips package initialization.
  Use trusted modules because Go may download dependencies or run build tools.

<!-- links -->

[schemadoc]: https://pkg.go.dev/github.com/woozymasta/schemadoc
[schema]: https://pkg.go.dev/github.com/woozymasta/schemadoc/schema
[constraints]: https://pkg.go.dev/github.com/woozymasta/schemadoc/constraints
[merge]: https://pkg.go.dev/github.com/woozymasta/schemadoc/merge
[modschema]: https://pkg.go.dev/github.com/woozymasta/schemadoc/modschema
[reflectschema]: https://pkg.go.dev/github.com/woozymasta/schemadoc/reflectschema
[goschema]: https://pkg.go.dev/github.com/woozymasta/schemadoc/goschema

[CLI guide]: cmd/schemadoc/doc/README.md
[command reference]: cmd/schemadoc/doc/CLI.md
[config reference]: cmd/schemadoc/doc/config.table.md
[JSON Schema]: testdata/generated/app.schema.json
[Markdown reference]: testdata/generated/app.doc.table.md
[HTML reference]: testdata/generated/app.doc.html
[preview]: https://html-preview.github.io/?url=https://github.com/WoozyMasta/schemadoc/blob/master/testdata/generated/app.doc.html
[YAML configuration]: testdata/generated/app.config.yaml
[custom template guide]: internal/templates/README.md
[validation example]: constraints/constraints_test.go#L17
[tag guide]: cmd/schemadoc/doc/README.md#go-source-and-tags

[invopop/jsonschema]: https://github.com/invopop/jsonschema
[kaptinlin/jsonschema]: https://github.com/kaptinlin/jsonschema
[swaggest/jsonschema-go]: https://github.com/swaggest/jsonschema-go
[google/jsonschema-go]: https://github.com/google/jsonschema-go
