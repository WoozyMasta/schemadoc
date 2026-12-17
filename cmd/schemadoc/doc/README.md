# schemadoc CLI

`schemadoc` keeps schema references and example configurations
in sync with JSON Schema or Go types.
It produces Markdown/HTML documentation and JSON/YAML examples,
either as individual commands or as one repeatable build pipeline.

For command syntax and flags, see the generated [CLI reference][].
For build fields, see the generated [config reference][].

## Basic workflow

For an existing schema, a single command is enough:

```bash
schemadoc schema2doc schema.json reference.md
```

For a project with several generated artifacts,
keep their inputs and outputs in `schemadoc.build.yaml`.
For example, generate a schema from a Go type,
then render documentation and a YAML example from it:

```yaml
schema: schemas/config.schema.json
mod2schema:
  module: .
  type: Config
  comments: plain
schema2doc:
  template: table
  output: docs/config.md
schema2yaml:
  output: config.example.yaml
```

Run from the project directory:

```bash
schemadoc build
schemadoc build --check
```

The first command generates the files.
The second compares expected content with existing files
and fails on the first difference or missing file,
without rewriting artifacts. Use the same config locally and in CI.
Relative paths resolve from the current working directory.

For multi-document YAML, point your editor at the
[build document schema](config.editor.schema.json). To export a local copy,
run `schemadoc config --editor-schema build.schema.json`. This schema
describes partial jobs, a standalone defaults document, and null overrides.
The CLI checks every merged job against [the full schema](config.schema.json).

## Pipeline model

Each YAML document is one job; separate jobs with `---`. Jobs run in file order.
Within a job, declared stages run in fixed order, regardless of YAML key order:

`mod2schema -> mod2doc -> mod2json -> mod2yaml -> merge`,
then `schema2json -> schema2doc -> schema2yaml`.

`schema` is the job's working file:
`mod2schema` writes it, `merge` modifies it, and `schema2*` stages consume it.
Omit stages you do not need. An existing schema can be the starting point.

Each job prepares its outputs before replacing any file. Earlier jobs remain
published if a later job fails. Replacement is per file, so a filesystem error
during publication can leave a partially updated job. Use regular files and
distinct output paths. An inferred example path that would overwrite the
schema gains an extra `.example` suffix before the extension.

Before publication, `build` checks output paths across the selected jobs.
Later jobs may read earlier outputs or check their contents. Jobs that
regenerate the same schema must use identical generation and merge settings.
Give every generated example and document a distinct destination.

When importing definitions, prefix and suffix rules also relocate local
references between the imported definitions. References inside literal
examples are left untouched. A relocation outside the imported definition
map fails. Keep independent resources under their own `$id`.

Pruning follows local JSON Pointers, including references through custom
paths and URIs resolving to the root `$id`. Targets must be objects or
booleans. When an anchor, external reference or nested resource prevents
complete local analysis, pruning conservatively keeps all definitions.

A YAML schema input must be a single document. Use JSON numbers and explicit
mapping keys. Timestamps stay strings. Aliases, YAML merge keys, non-finite
numbers and non-JSON numeric spellings are unsupported.

`mod2doc` instead renders a transient schema directly
from the sibling `mod2schema` Go target, before merge.
The document source path defaults to the job's schema path. Set
`source_path` or `source_raw_path` to override the inferred links.
`schema2doc` reflects the working schema,
including patches and imported definitions.
Go comments remain raw by default;
`comments: plain` normalizes them for portable schema descriptions.

`mod2json` and `mod2yaml`
also use the sibling `mod2schema` Go target and run before merge.
`mod2yaml` independently selects `comments: raw` (default) or `comments: plain`;
its YAML comments preserve paragraph breaks by default.
Use `schema2yaml` when the example must reflect merge changes.

Set `--source-raw-path` on the command line or `source_raw_path` on a build
stage to specify a published schema URL. The documentation commands use it
for the raw schema link. The YAML commands use it for the
`# yaml-language-server: $schema=...` comment. Without an override,
`schema2yaml` infers the location from the input file and `mod2yaml`
omits the comment.

```yaml
schema: schemas/config.schema.json
mod2schema:
  module: .
  type: Config
  comments: plain
mod2yaml:
  comments: raw
  output: config.example.yaml
```

One standalone `defaults:` document
can supply shared settings anywhere in the stream.
Jobs override its values: maps merge recursively, lists replace,
and `null` removes an inherited field or stage.
Explicit `false`, `0`, and empty strings
remain overrides subject to field validation.
A second defaults document is an error.
Defaults do not count towards `--index`;
`--check` applies to every selected job regardless of its `check` value.

When a job combines `mod2schema` with `merge`, check mode applies the patches
and imports to the generated schema in memory and compares the final result
with the file on disk.

## Configuration variables

Configuration values are literal by default. Pass `--expand-env` to `build`
or `merge --config` to enable variable substitution for that invocation.

```bash
OUTPUT_DIR=dist schemadoc build --expand-env
schemadoc merge --expand-env --config merge.yaml
```

```yaml
defaults:
  mod2schema:
    module: "${MODULE_DIR:-.}"
---
schema: "${OUTPUT_DIR:-schemas}/config.schema.json"
mod2schema:
  type: Config
schema2doc:
  title: "${DOC_TITLE:-Configuration}"
  wrap: ${DOC_WIDTH:-80}
```

* `${NAME}` reads a variable. An unset variable yields an empty string.
* `${NAME:-value}` uses a fallback for an unset or empty variable.
  `${NAME:=value}` also uses the fallback without changing the environment.
* `${NAME:?message}` fails when a required value is missing or empty.
* `$${NAME}` preserves a literal placeholder during expansion.

Quote string values. Leave numeric and boolean YAML placeholders unquoted.
Expansion runs before validation on all input documents, including defaults.
After inheritance, missing fields receive the defaults declared on the Go
configuration model. Explicit values take precedence. Removing an inherited
field with `null` makes its model default applicable again.

Keys, schema contents and template files are never expanded. Use trusted
configuration files and avoid secrets in variables used for output, paths
or diagnostics. Check mode uses the same environment as a normal build.

## Reusable example values

Supply one JSON or YAML mapping per Go model. Each key combines a generated
definition name and a serialized property name. The value replaces the
property's examples for every module stage in the job. A sequence represents
one array value. Unknown targets and invalid samples fail generation.

```yaml
schema: profile.schema.json
mod2schema:
  type: Profile
  examples: examples.yaml
mod2doc:
  format: yaml
  yaml:
    comments: false
mod2yaml:
  output: profile.yaml
```

For example, the following `examples.yaml` supplies valid map entries and
distinct names for two actions. The application's own loader should also
test the resulting profile for domain rules beyond JSON Schema.

```yaml
Selector.matchLabels:
  app: api
ResourcePolicy.rules:
  - name: remove-annotations
    match: {}
    remove: [.metadata.annotations]
  - name: protect-fields
    match: {}
    encrypt: [.data.*]
```

Use `yaml.comments: false` for no annotations, `true` for default annotations,
or a mapping to select individual kinds. The editor directive on a
file-backed YAML example is independent of these options.

## Go source and tags

The module commands analyze Go types with the active build settings.
Choose one grammar with `--tags`, `mod2schema.tags` or `goschema.Options.Tags`.
The same grammar applies to every field in a request.

* `compact` (default) accepts `jsonschema:"minimum=0,maximum=10,example=5"`.
  Repeat `enum` or `example` for multiple values. Escape a literal comma
  as `\\,` in the quoted Go tag.
* `separate` accepts `minimum:"0" maximum:"10" example:"5"`.
  Use comma-separated enum values or a JSON array, for example
  `enum:"[1,2,3]"`. Use `examples` for a JSON array of samples.
* `description` treats the entire `jsonschema` string as prose, including
  commas and equals signs.

For arrays, prefix item constraints with `items.` for each nesting level.
A field declared with `json:",omitempty"` or `json:",omitzero"` is optional.
Use `required` to override presence and `nullable` to allow JSON null.
Pointers alone do not enable null. A tag description overrides Go comments.
Go duration literals such as `default=5s` on `time.Duration` become
integer nanoseconds. Integer map keys use decimal property names,
with a minus sign allowed for signed keys.
Comments come from the selected package and reachable packages in the same
module. Third-party dependencies use export data.

### Migration from reflection-based tags

Reflection tag | Static generator
--- | ---
`title`, `description`, `format`, `pattern` | Field annotations and constraints
`minimum`, `maximum`, exclusive bounds, `multipleOf` | Exact JSON numbers
String lengths, item counts, `uniqueItems` | Container or item by keyword
`enum`, `default`, `example` | Typed literals, including booleans
`oneof_required`, `anyof_required` | Grouped object alternatives
`oneof_type`, `anyof_type` | Semicolon-separated types for dynamic fields
`oneof_ref`, `anyof_ref` | Local pointers for dynamic fields or array items
`anchor` | Emits `$anchor` for downstream consumers
`type` | Must agree with a known wire type
`jsonschema_description`, `jsonschema_extras` | Prose and extension keywords
Custom methods | Static property switches or explicit wire schemas

* In compact mode, scalar constraints such as `minLength` on a string slice
  apply to its items. Use `items.minLength` for explicit placement in either
  grammar. Repeat scalar `default` tags to build an array default.
* Use `oneof_required=group` on optional fields to require exactly one
  alternative. Fields with the same group name are required together.
  Use `anyof_required=group` when multiple alternatives may match.
* An array's `example` and `enum` describe items. Use `examples` with a
  JSON array of samples for complete arrays. Do not mix `example` with
  `examples`. Keep `jsonschema_extras` for `x-` extensions.
* Fixed-width integers carry their Go bounds. Native integers do not
  depend on the generation host's word size. Unsigned values cannot be
  negative. A conflicting type tag or unusable default is an error.
* Use explicit wire types for custom marshaling. Go callers can supply
  schema objects in `Options.WireTypes` keyed by fully qualified Go name,
  and sample lists in `Options.Examples` keyed by `Definition.property`.
* Use `errors.As` with `*goschema.FieldError` to inspect source positions,
  diagnostic codes and schema paths. Generated documents are compiled before
  publication. Validation of declared samples is separate from finding
  an example for an arbitrary constraint set.

Static analysis supports type aliases, instantiated generics and recursive
references. Name a concrete instantiation with a Go alias to use it as a root.
The analyzer recognizes local `JSONSchemaProperty` methods that dispatch on
literal property names and return typed nil conversions with a nil fallback.
It cannot infer arbitrary marshaling logic or run custom schema methods.
Use explicit Go wire types for custom encodings.

Remove `--jsonschema-version` and `jsonschema_version` from existing jobs.
The Go API no longer exposes `Options.JSONSchemaVersion`,
`BuildProgramSource` or `ErrMainPackageUnsupported`.
A `modschema.Generator` caches package snapshots.
Call `Reset()` after changing source files, dependencies or build settings.

## Important constraints

* Go analysis requires `go` in `PATH`. It supports `package main`.
  Use a local module directory containing `go.mod` or a versioned remote
  module. Specify a full import path for a subpackage.
* Use trusted sources. The toolchain may download dependencies or invoke
  build tools. Model initializers are never run.
  `@latest` is non-deterministic and rejected in check mode.
* `mod2doc` comments default to `raw`, independently of `mod2schema.comments`.
  If external type names collide, use `mod2schema.type_namer: full`.
* Local references use URI fragments with JSON Pointer tokens.
  Plain-name anchors and automatic remote resolution remain unsupported.

<!-- links -->

[CLI reference]: CLI.md
[config reference]: config.table.md
