<!-- markdownlint-disable MD024 -->
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog][],
and this project adheres to [Semantic Versioning][].

<!--
## Unreleased

### Added
### Changed
### Removed
-->

## [0.14.0][] - 2026-12-17

### Added

* Generate schemas from `go/types`
  with `modschema` or from runtime values with `reflectschema`.
  Edit JSON and YAML schemas with `schema` and validate data with `constraints`.
* `--tags` adds `separate` and `description` modes alongside `compact`.
  Tag errors point to the Go field.
* `schema2yaml` and `mod2yaml` accept `--source-raw-path` or `source_raw_path`
  to set the schema URL for YAML editors.
* Build files gain an editor schema and reusable example values.
  `build` and `merge --config` support `--expand-env`.

### Changed

* **Breaking** - Go 1.26 or newer is required.
* **Breaking** -
  `ExampleError` replaces `MaterializationError`.
  `Category` was removed. Use `Code` with the new `Example*` constants.
  Code strings and `errors.Is` matches are unchanged.
* **Breaking** -
  Use `GenerateExample(schema, ExampleOptions{...})` for JSON and YAML.
  Set `Options.Example` to embed an example in rendered docs.
  `ExampleOptions.YAMLComments` now takes a pointer.
* **Breaking** -
  `modschema.Generate` takes a context and a `modschema.Source`.
  Put shared generation settings in `goschema.Options`.
  Defaults are applied automatically.
  Reuse zero-value `modschema.Generator` and call `Reset` after source changes.
  The generator no longer needs to be closed.
* **Breaking** -
  Merge operations, conflict policies and rename modes are typed.
  `merge.SourceLoader` is a function. Pass nil for filesystem access.
  Use `merge.DecodeFile` and `merge.PlanImports` instead of `PlanImportsFile`.
* **Breaking** -
  `modschema` now analyzes Go source statically.
  It no longer creates a temporary Go module or runs a generated
  `invopop/jsonschema` helper. This avoids executing package initializers
  and custom model methods during schema generation.
  Use trusted sources because Go can still download dependencies
  and run build tools.
* `modschema` supports `package main` and emits fixed-width integer bounds.
* YAML schema inputs preserve numeric precision and treat dates as strings.
  Use one document with JSON-compatible numbers, no aliases or merge keys.

### Fixed

* Keep local references intact
  when renaming imported definitions or pruning unused ones.
* `build --check` compares the final merged schema. Builds reject conflicting
  output paths and prepare each job's outputs before replacing files.

### Removed

* **Breaking** - `templates` and `cmd/schemadoc/buildcfg` are now internal.
  Use `schemadoc.BuiltinTemplate` and `schemadoc.BuiltinTemplateNames`
  to access the bundled templates.
* **Breaking** - Removed `SchemaModel`, `SchemaSourceURL` and the built-in
  template read and parse error sentinels. Set `Options.SourceRawPath`
  to override the inferred schema link.
* Removed `--jsonschema-version` and the `jsonschema_version` config key.
  `modschema` no longer exposes `Options.JSONSchemaVersion`,
  `BuildProgramSource` or `ErrMainPackageUnsupported`.

[0.14.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.13.0...v0.14.0

## [0.13.0][] - 2026-10-28

### Added

* `mod2json` and `mod2yaml` commands and build stages
  generate examples directly from Go types;
  `mod2yaml` selects raw or plain Go comments independently.

[0.13.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.12.0...v0.13.0

## [0.12.0][] - 2026-10-27

### Changed

* Breaking:
  `required` may include optional properties to produce a valid example;
  `all` may omit conflicting properties.
  Regenerate JSON/YAML and embedded examples when upgrading.
* `all` examples prefer distinct `oneOf` alternatives
  in homogeneous arrays when the complete example remains valid.
* Failed example search now reports `unsupported_materialization`;
  `unsatisfiable` is reserved for proven contradictions.

### Fixed

* Combine common constraints with `oneOf`/`anyOf` branches
  and retry child values when parent constraints reject them;
  nested object property searches use independent retry budgets.
* Preserve nested error paths for required properties when example search fails.
* Apply complete dependency schemas and transitive property dependencies,
  including legacy `dependencies`, and resolve required values through
  `patternProperties`, `additionalProperties`, and `unevaluatedProperties`.

[0.12.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.11.0...v0.12.0

## [0.11.0][] - 2026-10-21

### Added

* A global build `defaults` document anywhere in a YAML stream,
  with recursive map inheritance, list replacement, and null removal.
  The editor schema does not yet describe defaults or partial jobs.
* Build `--check` (`-c`) to check all selected artifacts without rewriting them,
  using the same config for generation and CI.
* Build `mod2doc` stage to render Go documentation independently of the
  persisted schema and merge results, inheriting its target from `mod2schema`.
* Opt-in plain Go comment descriptions through `--comments plain` (`-C`),
  `modschema.Options.Comments`, and build `comments` settings.
  Raw comments remain the default; `mod2doc` selects its mode independently.
* Opt-in full-path external definition names through `--type-namer full`,
  `modschema.Options.TypeNamer`, and build `mod2schema.type_namer`.
* Build `mod2schema.jsonschema_version` to override the reflection dependency.
* Reusable `modschema.Generator` sessions with explicit cleanup;
  build jobs share prepared helper modules to avoid repeated module setup.
* `modschema.GenerateContext` and `Generator.GenerateContext` for cancellable
  module setup, subprocess execution, and waiting for a busy generator.

### Changed

* Reorganized CLI and library guides
  around workflows and executable API examples,
  with explicit guidance on the trust boundary of Go reflection.

### Fixed

* Accept valid local `go.mod` directives containing tabs or inline comments.
* Reject schema definition-name collisions and identify both conflicting
  Go types instead of emitting ambiguous schemas.

[0.11.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.10.1...v0.11.0

## [0.10.1][] - 2026-10-20

### Fixed

* Markdown property paths stop expanding recursive schema references
  while preserving distinct non-recursive paths.

[0.10.1]: https://github.com/WoozyMasta/schemadoc/compare/v0.10.0...v0.10.1

## [0.10.0][] - 2026-09-18

### Added

* `SourcePath`/`SourceRawPath` overrides in the rendering API,
  CLI, and `schema2doc` build configuration.

[0.10.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.9.0...v0.10.0

## [0.9.0][] - 2026-09-17

### Added

* `root_id` in build configuration and `--root-id` for module reflection
  to override the generated root JSON Schema `$id`.

### Changed

* Root schema identifiers are applied after Go reflection and schema extensions,
  preserving local definition references.

[0.9.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.8.0...v0.9.0

## [0.8.0][] - 2026-09-17

### Added

* Custom templates can declare output extensions, post-processors,
  and output-specific generated-file notes through template metadata.

### Changed

* Schema path identity is now structured
  and local JSON Pointer resolution is strict, deterministic, and network-free.
* Draft 5 aliases use Draft 4-compatible semantic handling.
* Effective schema access now centralizes dialect-aware `$ref`,
  composition, keyword access, and annotation precedence.
* Example generation now selects validated candidates
  and reports structured materialization failures.
* YAML example comments now use independent controls for titles,
  descriptions, defaults, enums, examples, and annotation formatting.
* YAML example comments now follow effective schemas
  for dynamic map keys and tuple array positions.
* Schemas with root content and `$defs`/`definitions`
  now render both the root content and named definitions.
* Definition reference discovery now covers schema-bearing dependency,
  property-name, composition, array, and dynamic-reference keywords.
* `schema2doc.format` documentation now matches runtime behavior:
  embedded examples remain disabled until a format is selected.
* Structured object and array annotations are summarized in document attributes
  instead of being rendered as long inline JSON values.
* `$vocabulary` is recognized as a standard JSON Schema keyword.

### Removed

* `DisableExampleComments` from the Go API and build configuration.
* `--disable-example-comments` CLI flag.

[0.8.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.7.1...v0.8.0

## [0.7.1][] - 2026-09-05

### Changed

* Local module targets with a `/vN` major-version suffix
  now use a Go-compatible placeholder requirement version
  in the temporary helper module.

[0.7.1]: https://github.com/WoozyMasta/schemadoc/compare/v0.7.0...v0.7.1

## [0.7.0][] - 2026-08-29

### Added

* `--show-internal-keywords` and `show_internal_keywords`
  to include renderer-specific schema keywords in generated documentation.

### Changed

* `x-order` is now applied consistently to YAML examples,
  definition headings, and Markdown/HTML table of contents entries.
* Internal schema keywords such as `x-order`
  are hidden from documentation by default.
* File-backed YAML examples now include a `yaml-language-server` schema hint;
  GitHub-backed schemas use their Raw URL when available.

[0.7.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.6.0...v0.7.0

## [0.6.0][] - 2026-08-14

### Added

* `--footer` for `schema2doc` and `mod2doc`,
  plus `schema2doc.footer` in build configuration,
  to include schemadoc version metadata.

### Changed

* Improved Markdown documentation generation for Go doc comments,
  including lists and preformatted blocks.
* Generated documents no longer include schemadoc version metadata by default.
* Generated CLI and schema documentation now use a canonical program name
  and include generator metadata.

[0.6.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.5.3...v0.6.0

## [0.5.3][] - 2026-05-02

### Changed

* Updated `github.com/woozymasta/flags`

[0.5.3]: https://github.com/WoozyMasta/schemadoc/compare/v0.5.2...v0.5.3

## [0.5.2][] - 2026-05-02

### Added

* New CLI flag `--jsonschema-version` for `mod2schema` and `mod2doc` to
  override helper dependency version for `github.com/invopop/jsonschema`.

### Changed

* Replaced `github.com/jessevdk/go-flags` with `github.com/woozymasta/flags`
* `modschema` helper now pins `github.com/invopop/jsonschema`
  to `v0.14.0` by default.
* Added default `go >= 1.24` precheck for `modschema` helper
  when `--jsonschema-version` is not provided.

### Fixed

* `modschema` Go version precheck now probes local toolchain in isolated
  context and no longer triggers toolchain auto-downloads from unrelated
  project `go.mod` files.

[0.5.2]: https://github.com/WoozyMasta/schemadoc/compare/v0.5.1...v0.5.2

## [0.5.1][] - 2026-03-27

### Changed

* `merge` command now uses `go.yaml.in/yaml/v3` directly for YAML processing.
* Removed dependency on `github.com/invopop/yaml` and related transitives.

[0.5.1]: https://github.com/WoozyMasta/schemadoc/compare/v0.5.0...v0.5.1

## [0.5.0][] - 2026-03-26

### Added

* YAML-based `build` orchestration pipeline for multi-stage generation:
  schema reflection, merge, docs rendering, and JSON/YAML example generation.
* Separated packages `modschema` for schema generation from Go types
* Package `merge` for deterministic schema composition.
* Support for hiding non-standard schema keywords in rendered docs.
* Validation for unsupported reflection targets,
  including `package main` in module reflection.

### Changed

* CLI refactored into command-scoped modules with cleaner execution boundaries.
* Renamed commands `schema2md` and `mod2md` to `schema2doc` and `mod2doc`.

### Fixed

* TOC hierarchy rendering in HTML output.
* Rendering of constraint values (for example regex `pattern`) in docs.

[0.5.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.4.0...v0.5.0

## [0.4.0][] - 2026-03-21

### Added

* `schema2md` and `mod2md` now support rendering HTML output with
  `--template html`.
* `schema2md` and `mod2md` now support adding custom top-level description
  to rendered output with `--description`.

### Changed

* Markdown built-in templates (`list` and `table`) now render optional
  top-level description and optional generation footer.

### Fixed

* `mod2schema` and `mod2md` now correctly resolve local module replacement
  chains from `go.mod replace` and module graph (`go list -m -json all`),
  including local workspace (`go.work`) scenarios.

[0.4.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.3.2...v0.4.0

## [0.3.2][] - 2026-03-07

### Fixed

* Fixed broken example markdown file links in `schema2md` output.

[0.3.2]: https://github.com/WoozyMasta/schemadoc/compare/v0.3.1...v0.3.2

## [0.3.1][] - 2026-03-07

### Added

* Comments about automatic generation to Markdown template files:
  `<!-- Automatically generated file, do not modify! -->`
* Nested TOC entries rendering in markdown docs based on
  definition reference graph.
* Per-segment path links in `Path` and `Paths` output when target
  anchors can be resolved.
* `mod2schema` helper `TypeNamer` to avoid `$defs` name collisions
  for same-named types from different packages.
* Markdown header now includes GitHub source links:
  `Source file` (browser URL) and `Source URL` (`Raw schema URL`) when schema
  ID and source path allow URL resolution.
* Embedded YAML example now includes
  `# yaml-language-server: $schema=...` when raw schema URL is available.

### Changed

* `$ref` attributes are now rendered as readable markdown links to local
  definition sections when possible, while preserving raw pointer value.
* Table cells are now normalized to single line.
* Header metadata labels are now more user-friendly.

[0.3.1]: https://github.com/WoozyMasta/schemadoc/compare/v0.3.0...v0.3.1

## [0.3.0][] - 2026-03-06

### Added

* `mod2schema` and `mod2md` now support `--key-namer` with
  `none|snake|kebab|lower` strategies for fields without explicit `json` tags.

### Changed

* `render_attributes` now expands nested schema-like keywords into readable
  attribute rows (for example `Items type`, `Items enum`, `Items examples`)
  instead of one dense inline line.
* String values in inline render output are shown without JSON quotes for
  better readability.
* Example generation for arrays now uses all `items.examples` values when they
  are present.

[0.3.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.2.0...v0.3.0

## [0.2.0][] - 2026-02-20

### Added

* Example document generation API in package: `GenerateExample(...)`,
  `GenerateExampleJSON(...)`, `GenerateExampleYAML(...)`.
* CLI commands `schema2json` and `schema2yaml` for direct example output.
* YAML example comments from schema metadata `title` and `description`.

### Changed

* `schema2md` and `mod2md` can now embed generated embedded example payload
  at the end of markdown.

[0.2.0]: https://github.com/WoozyMasta/schemadoc/compare/v0.1.0...v0.2.0

## [0.1.0][] - 2026-02-19

### Added

* First public release

[0.1.0]: https://github.com/WoozyMasta/schemadoc/tree/v0.1.0

<!--links-->
[Keep a Changelog]: https://keepachangelog.com/en/1.1.0/
[Semantic Versioning]: https://semver.org/spec/v2.0.0.html
