// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

// cliOptions describes schemadoc CLI flags and subcommands.
type cliOptions struct {
	Config           configCommand           `command:"config"      description:"Generate config example"`
	Template         templateCommand         `command:"template"    description:"Print built-in template"`
	SchemaMerge      schemaMergeCommand      `command:"merge"       description:"Merge JSON Schema documents"`
	Build            buildCommand            `command:"build"       description:"Run jobs from config file"`
	ModuleToSchema   moduleToSchemaCommand   `command:"mod2schema"  description:"Generate JSON Schema from Go type"`
	ModuleToJSON     moduleToJSONCommand     `command:"mod2json"    description:"Generate example JSON from Go type"`
	ModuleToYAML     moduleToYAMLCommand     `command:"mod2yaml"    description:"Generate example YAML from Go type"`
	SchemaToJSON     schemaToJSONCommand     `command:"schema2json" description:"Generate example JSON payload from schema"`
	SchemaToYAML     schemaToYAMLCommand     `command:"schema2yaml" description:"Generate example YAML payload from schema"`
	ModuleToMarkdown moduleToMarkdownCommand `command:"mod2doc"     description:"Generate docs from Go type"`
	SchemaToDoc      schemaToDocCommand      `command:"schema2doc"  description:"Generate docs from JSON Schema"`
}

// moduleSourceFlags groups common module source analysis flags.
type moduleSourceFlags struct {
	Comments    string `long:"comments"   description:"Go comment descriptions: preserve raw text or normalize to plain text"          default:"raw"     choices:"raw;plain" short:"C"`
	PackagePath string `long:"package"    description:"Go package import path where type is declared (optional; default: module path)" short:"p"`
	TypeName    string `long:"type"       description:"Go type name (for example: Config)" short:"y" required:"yes"`
	KeyNamer    string `long:"key-namer"  description:"Field name style for fields without explicit json tags"                         default:"none"    choices:"none;snake;kebab;lower"`
	TypeNamer   string `long:"type-namer" description:"External definition names: package base or full import path with stable hash"   default:"package" choices:"package;full"`
	RootID      string `long:"root-id"    description:"Override generated root JSON Schema $id (absolute URI without fragment)"`
	Tags        string `long:"tags"       description:"Schema tag syntax"                                                              default:"compact" choices:"compact;separate;description"`
}

// markdownRenderFlags groups document rendering flags.
type markdownRenderFlags struct {
	TemplatePath         string `long:"template-file"          description:"Path to custom document template (.gotmpl)" short:"f"`
	Title                string `long:"title"                  description:"Document title" short:"T" default:"schema reference"`
	Description          string `long:"description"            description:"Optional top-level document description under title" short:"d"`
	SourcePath           string `long:"source-path"            description:"Source path shown in document metadata"`
	SourceRawPath        string `long:"source-raw-path"        description:"Raw schema URL shown in document metadata"`
	ListMarker           string `long:"list-marker"            description:"List marker used in generated lists" short:"l" default:"*" choices:"-;*"`
	WrapWidth            int    `long:"wrap"                   description:"Wrap width for plain text descriptions" short:"w" default:"80" validate-min:"1"`
	HideExtraKeywords    bool   `long:"hide-extra-keywords"    description:"Hide non-standard schema keywords in Attributes"`
	ShowInternalKeywords bool   `long:"show-internal-keywords" description:"Show renderer-specific schema keywords in Attributes"`
	Footer               bool   `long:"footer"                 description:"Include schemadoc version footer in generated output"`
}

// templateSelectFlags groups built-in template selection flags.
type templateSelectFlags struct {
	TemplateName string `short:"t" default:"list" long:"template" choices:"list;table;html" description:"Built-in template style"`
}

// exampleModeFlags groups example mode flags.
type exampleModeFlags struct {
	Mode string `short:"m" long:"mode" default:"all" choices:"all;required" description:"More (all) or fewer (required) optional fields"`
}

// jsonFormatFlags groups JSON output formatting flags.
type jsonFormatFlags struct {
	IndentType string `long:"indent-type" description:"JSON indentation type"              default:"space" choices:"space;tab"`
	Indent     int    `long:"indent"      description:"JSON indentation width"             default:"2" validate-min:"1"`
	Minify     bool   `long:"minify"      description:"Write compact minified JSON output"`
}

// yamlExampleFlags groups YAML example output flags.
type yamlExampleFlags struct {
	CommentExamples string `long:"comments-examples"       description:"Schema examples to include in comments" default:"scalar" choices:"none;scalar;all"`
	CommentFormat   string `long:"comments-example-format" description:"Annotation value format" default:"block" choices:"inline;block"`
	CommentSpacing  string `long:"comments-spacing"        description:"Annotation comment spacing" default:"compact" choices:"compact;full"`
	Indent          int    `long:"indent"                  description:"YAML indentation width" default:"2" validate-min:"1"`
	NoTitles        bool   `long:"no-titles"               description:"Disable schema title comments"`
	NoDescriptions  bool   `long:"no-descriptions"         description:"Disable schema description comments"`
	NoDefaults      bool   `long:"no-defaults"             description:"Disable schema default comments"`
	NoEnums         bool   `long:"no-enums"                description:"Disable schema enum comments"`
}

// moduleYAMLExampleFlags preserves paragraph breaks by default for Go comments.
type moduleYAMLExampleFlags struct {
	CommentExamples string `long:"comments-examples"       description:"Examples in comments" default:"scalar" choices:"none;scalar;all"`
	CommentFormat   string `long:"comments-example-format" description:"Annotation value format" default:"block" choices:"inline;block"`
	CommentSpacing  string `long:"comments-spacing"        description:"Annotation comment spacing" default:"full" choices:"compact;full"`
	Indent          int    `long:"indent"                  description:"YAML indentation width" default:"2" validate-min:"1"`
	NoTitles        bool   `long:"no-titles"               description:"Disable schema title comments"`
	NoDescriptions  bool   `long:"no-descriptions"         description:"Disable schema description comments"`
	NoDefaults      bool   `long:"no-defaults"             description:"Disable schema default comments"`
	NoEnums         bool   `long:"no-enums"                description:"Disable schema enum comments"`
}

// markdownExampleFlags groups embedded example mode and format flags.
type markdownExampleFlags struct {
	Mode   string `short:"m" long:"mode"   choices:"all;required" description:"More (all) or fewer (required) optional fields" default:"all"`
	Format string `short:"F" long:"format" choices:"json;yaml"    description:"Embedded example format (omit to disable embedding)"`
}

// moduleToMarkdownCommand wraps module-to-schema and schema-to-doc flows.
type moduleToMarkdownCommand struct {
	runner *cliRunner // command I/O and build state

	ModuleFlags moduleSourceFlags `group:"Go Source"`
	Args        struct {
		Module string `positional-arg-name:"module" description:"Local module directory or remote module@version (optional; default: .)" default:"."`
		Output string `positional-arg-name:"output" description:"Output document file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	ExampleFlags  markdownExampleFlags `group:"Embedded Example"`
	TemplateFlags templateSelectFlags  `group:"Template Select"`
	RenderFlags   markdownRenderFlags  `group:"Document Render"`
	JSONFlags     jsonFormatFlags      `group:"JSON Output" namespace:"json"`
	YAMLFlags     yamlExampleFlags     `group:"YAML Output" namespace:"yaml"`
}

// moduleToSchemaCommand generates JSON Schema from a Go module model.
type moduleToSchemaCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Module string `positional-arg-name:"module" description:"Local module directory or remote module@version (optional; default: .)" default:"."`
		Output string `positional-arg-name:"output" description:"Output schema file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	ModuleFlags moduleSourceFlags `group:"Go Source"`
	JSONFlags   jsonFormatFlags   `group:"JSON Format" namespace:"json"`
}

// moduleToJSONCommand generates a JSON example directly from a Go type.
type moduleToJSONCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Module string `positional-arg-name:"module" description:"Local module directory or remote module@version" default:"."`
		Output string `positional-arg-name:"output" description:"Output JSON file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	ModuleFlags  moduleSourceFlags `group:"Go Source"`
	ExampleFlags exampleModeFlags  `group:"Example Generate"`
	JSONFlags    jsonFormatFlags   `group:"JSON Format" namespace:"json"`
}

// moduleToYAMLCommand generates a YAML example directly from a Go type.
type moduleToYAMLCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Module string `positional-arg-name:"module" description:"Local module directory or remote module@version" default:"."`
		Output string `positional-arg-name:"output" description:"Output YAML file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	ModuleFlags   moduleSourceFlags      `group:"Go Source"`
	SourceRawPath string                 `long:"source-raw-path" description:"Schema URL for the YAML language server"`
	ExampleFlags  exampleModeFlags       `group:"Example Generate"`
	YAMLFlags     moduleYAMLExampleFlags `group:"YAML Output" namespace:"yaml"`
}

// schemaToDocCommand converts schema JSON to docs.
type schemaToDocCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Input  string `positional-arg-name:"input"  description:"Input schema file path (optional; stdin when omitted)"`
		Output string `positional-arg-name:"output" description:"Output document file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	ExampleFlags  markdownExampleFlags `group:"Embedded Example"`
	TemplateFlags templateSelectFlags  `group:"Template Select"`
	RenderFlags   markdownRenderFlags  `group:"Document Render"`
	JSONFlags     jsonFormatFlags      `group:"JSON Output" namespace:"json"`
	YAMLFlags     yamlExampleFlags     `group:"YAML Output" namespace:"yaml"`
}

// schemaToJSONCommand generates example JSON payload from schema.
type schemaToJSONCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Input  string `positional-arg-name:"input"  description:"Input schema file path (optional; stdin when omitted)"`
		Output string `positional-arg-name:"output" description:"Output json file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	ExampleFlags exampleModeFlags `group:"Example Generate"`
	JSONFlags    jsonFormatFlags  `group:"JSON Format" namespace:"json"`
}

// schemaToYAMLCommand generates example YAML payload from schema.
type schemaToYAMLCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Input  string `positional-arg-name:"input"  description:"Input schema file path (optional; stdin when omitted)"`
		Output string `positional-arg-name:"output" description:"Output yaml file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	SourceRawPath string           `long:"source-raw-path" description:"Schema URL for the YAML language server"`
	ExampleFlags  exampleModeFlags `group:"Example Generate"`
	YAMLFlags     yamlExampleFlags `group:"YAML Output" namespace:"yaml"`
}

// configCommand generates config example.
type configCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Output string `description:"Output file path (optional; stdout when omitted)" positional-arg-name:"output"`
	} `positional-args:"yes"`

	Mode         string `long:"mode"          description:"More (all) or fewer (required) optional fields" short:"m" default:"all" choices:"all;required"`
	EditorSchema bool   `long:"editor-schema" description:"Emit the JSON Schema for partial jobs and defaults"`
}

// templateCommand exports built-in template.
type templateCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Output string `positional-arg-name:"output" description:"Output template file path (optional; stdout when omitted)"`
	} `positional-args:"yes"`

	TemplateFlags templateSelectFlags `group:"Template Select"`
}

// schemaMergeCommand merges schemas using replace/merge actions.
type schemaMergeCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		Input  string `positional-arg-name:"input"  description:"Input schema path (optional; overrides config source)"`
		Output string `positional-arg-name:"output" description:"Output schema path (optional; overrides config target)"`
	} `positional-args:"yes"`

	MergeFlags schemaMergeFlags `group:"Schema Merge"`
}

// schemaMergeMap parses repeated key=value mappings for merge flags.
type schemaMergeMap map[string]string

// schemaMergeFlags groups merge CLI flags.
type schemaMergeFlags struct {
	Replace              schemaMergeMap `long:"replace"                description:"Replace target node: <target-pointer>=<source-file[#/pointer]>" value-name:"<target=source>"`
	Merge                schemaMergeMap `long:"merge"                  description:"Deep-merge object node: <target-pointer>=<source-file[#/pointer]>" value-name:"<target=source>"`
	MergeDefs            schemaMergeMap `long:"merge-defs"             description:"Merge source object fields into target object: <target-pointer>=<source-file[#/pointer]>" value-name:"<target=source>"`
	ConfigPath           string         `long:"config"                 description:"Merge config file path (yaml/json)"`
	Format               string         `long:"format"                 description:"Output format (inferred from output extension when omitted)" choices:"json;yaml" short:"f"`
	ArrayOp              string         `long:"array-op"               description:"Array mode for CLI map operations" choices:"replace;append;append-unique"`
	ObjectOp             string         `long:"object-op"              description:"Object mode for CLI map operations" choices:"merge;replace"`
	ExpandEnv            bool           `long:"expand-env"             description:"Expand environment variables in merge config values"`
	Check                bool           `long:"check"                  description:"Check rendered output against output file and exit non-zero on diff" short:"c"`
	InPlace              bool           `long:"inplace"                description:"Write result to source schema path when output path is not provided"`
	PruneUnreachableDefs bool           `long:"prune-unreachable-defs" description:"Remove unreachable entries from $defs after merge"`
}

// buildCommand executes schemadoc jobs from config document.
type buildCommand struct {
	runner *cliRunner // command I/O and build state

	Args struct {
		ConfigPath string `description:"Config path (optional; default: ./schemadoc.build.yaml)" positional-arg-name:"config"`
	} `positional-args:"yes"`

	ConfigIndex int  `long:"index"      description:"Config document index: 0 runs all documents, 1..N runs one document" short:"i" default:"0" validate-min:"0"`
	ExpandEnv   bool `long:"expand-env" description:"Expand environment variables in build config values"`
	Check       bool `long:"check"      description:"Check all selected build outputs without writing files"              short:"c"`
}
