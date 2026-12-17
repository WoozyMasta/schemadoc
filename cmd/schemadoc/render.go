// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/woozymasta/schemadoc"
	"github.com/woozymasta/schemadoc/internal/sourceurl"
	"github.com/woozymasta/schemadoc/modschema"
	"go.yaml.in/yaml/v3"
)

// markdownRenderRequest stores markdown rendering request parameters.
type markdownRenderRequest struct {
	TemplateName         string               // built-in layout selected by the command
	Title                string               // document heading override
	Description          string               // introductory text for the reference
	SourcePath           string               // display path for the input schema
	SourceRawPath        string               // explicit URL for downloading the schema
	TemplatePath         string               // custom template file overriding the built-in layout
	ListMarker           string               // bullet used when normalizing descriptions
	ExampleMode          string               // selects the properties to include in a sample
	ExampleFmt           string               // serialization format of the embedded sample
	OutputPath           string               // file destination, empty for standard output
	ExampleOut           exampleOutputOptions // shared formatting settings for generated samples
	WrapWidth            int                  // preferred line width for prose
	HideExtraKeywords    bool                 // omits unrecognized keywords from the reference
	ShowInternalKeywords bool                 // includes implementation-specific schema metadata
	Footer               bool                 // includes CLI build information in the document
}

// jsonOutputOptions stores JSON formatting options for CLI output.
type jsonOutputOptions struct {
	IndentType string // selects tabs or spaces
	Indent     int    // units per nesting level
	Minify     bool   // suppresses indentation and newlines
}

// yamlOutputOptions stores YAML formatting/comment options for CLI output.
type yamlOutputOptions struct {
	Comments *yamlCommentOptions // optional annotation policy
	Indent   int                 // spaces per nesting level
}

// yamlCommentOptions stores independent schema annotation comment settings.
type yamlCommentOptions struct {
	Examples     string // which example values to include
	Format       string // layout for example values
	Spacing      string // paragraph spacing policy
	Titles       bool   // include schema titles
	Descriptions bool   // include field documentation
	Defaults     bool   // include default values
	Enums        bool   // include allowed values
}

// exampleOutputOptions stores JSON/YAML example output options.
type exampleOutputOptions struct {
	SourceRawPath string            // explicit schema URL for YAML editors
	YAML          yamlOutputOptions // formatting for annotated YAML samples
	JSON          jsonOutputOptions // formatting for JSON samples
}

// runModuleToExample analyzes a Go type and renders an example without a schema file.
func (runner *cliRunner) runModuleToExample(
	options *modschema.Source,
	mode string,
	format schemadoc.ExampleFormat,
	output string,
	formatting exampleOutputOptions,
) error {
	schema, _, err := modschema.Generate(context.Background(), *options)
	if err != nil {
		return fmt.Errorf("generate schema: %w", err)
	}

	content, err := generateModuleExample(schema, mode, format, formatting)
	if err != nil {
		return err
	}

	if err := writeBytes(runner.stdout, output, content, "example"); err != nil {
		return err
	}

	runner.logf("mod2%s: module=%s package=%s type=%s output=%s status=ok",
		format,
		firstNonEmpty(options.Module, "."),
		firstNonEmpty(options.Package, "-"),
		options.Type,
		firstNonEmpty(output, "-"))

	return nil
}

// generateModuleExample renders a generated schema without inventing a schema file URL.
func generateModuleExample(
	schema []byte,
	mode string,
	format schemadoc.ExampleFormat,
	formatting exampleOutputOptions,
) ([]byte, error) {
	selectedMode, err := parseExampleMode(mode)
	if err != nil {
		return nil, err
	}

	content, err := schemadoc.GenerateExample(schema, toExampleOptions(selectedMode, format, formatting))
	if err != nil {
		return nil, fmt.Errorf("generate %s %s example: %w", selectedMode, format, err)
	}

	if format == schemadoc.ExampleFormatYAML {
		content = addYAMLSchemaComment(content, nil, "", formatting.SourceRawPath)
	}

	return content, nil
}

// runModuleToMarkdown executes module-to-markdown flow without temporary schema files.
func (runner *cliRunner) runModuleToMarkdown(
	moduleOptions *modschema.Source,
	request *markdownRenderRequest,
) error {
	schemaBytes, sourcePath, err := modschema.Generate(context.Background(), *moduleOptions)
	if err != nil {
		return fmt.Errorf("generate schema: %w", err)
	}

	if err := runner.runSchemaToDocBytes(schemaBytes, sourcePath, request); err != nil {
		return err
	}

	runner.logf(
		"mod2doc: module=%s package=%s type=%s output=%s status=ok",
		firstNonEmpty(moduleOptions.Module, "."),
		firstNonEmpty(moduleOptions.Package, "-"),
		moduleOptions.Type,
		firstNonEmpty(request.OutputPath, "-"),
	)

	return nil
}

// runModuleToSchema executes module-to-schema flow and writes result to stdout or file.
func (runner *cliRunner) runModuleToSchema(
	moduleOptions *modschema.Source,
	outputPath string,
	jsonOptions jsonOutputOptions,
) error {
	schemaBytes, _, err := modschema.Generate(context.Background(), *moduleOptions)
	if err != nil {
		return fmt.Errorf("generate schema: %w", err)
	}

	formattedSchema, err := formatSchemaOutput(schemaBytes, outputPath, jsonOptions)
	if err != nil {
		return fmt.Errorf("format schema: %w", err)
	}

	if err := writeBytes(runner.stdout, outputPath, formattedSchema, "schema"); err != nil {
		return err
	}

	runner.logf(
		"mod2schema: module=%s package=%s type=%s output=%s status=ok",
		firstNonEmpty(moduleOptions.Module, "."),
		firstNonEmpty(moduleOptions.Package, "-"),
		moduleOptions.Type,
		firstNonEmpty(outputPath, "-"),
	)

	return nil
}

// runSchemaToDoc executes schema-to-doc flow and writes result to stdout or file.
func (runner *cliRunner) runSchemaToDoc(inputPath string, render *markdownRenderRequest) error {
	schemaBytes, sourcePath, err := readSchemaInput(inputPath, runner.stdin)
	if err != nil {
		return fmt.Errorf("read schema input: %w", err)
	}

	if err := runner.runSchemaToDocBytes(schemaBytes, sourcePath, render); err != nil {
		return err
	}

	runner.logf(
		"schema2doc: input=%s output=%s template=%s status=ok",
		firstNonEmpty(strings.TrimSpace(inputPath), "(stdin)"),
		firstNonEmpty(strings.TrimSpace(render.OutputPath), "-"),
		firstNonEmpty(strings.TrimSpace(render.TemplateName), "list"),
	)

	return nil
}

// runSchemaToExample generates example payload for selected mode and format.
func (runner *cliRunner) runSchemaToExample(
	mode,
	format,
	inputPath,
	outputPath string,
	options exampleOutputOptions,
) error {
	schemaBytes, sourcePath, err := readSchemaInput(inputPath, runner.stdin)
	if err != nil {
		return fmt.Errorf("read schema input: %w", err)
	}

	selectedMode, err := parseExampleMode(mode)
	if err != nil {
		return err
	}

	selectedFormat, err := parseExampleFormat(format)
	if err != nil {
		return err
	}

	content, err := schemadoc.GenerateExample(schemaBytes, toExampleOptions(selectedMode, selectedFormat, options))
	if err != nil {
		return fmt.Errorf(
			"generate %s %s example: %w",
			selectedMode,
			selectedFormat,
			err,
		)
	}

	if selectedFormat == schemadoc.ExampleFormatYAML {
		content = addYAMLSchemaComment(content, schemaBytes, sourcePath, options.SourceRawPath)
	}

	if err := writeBytes(runner.stdout, outputPath, content, "example"); err != nil {
		return err
	}

	runner.logf(
		"schema2%s: input=%s output=%s mode=%s status=ok",
		strings.ToLower(strings.TrimSpace(format)),
		firstNonEmpty(strings.TrimSpace(inputPath), "(stdin)"),
		firstNonEmpty(strings.TrimSpace(outputPath), "-"),
		firstNonEmpty(strings.TrimSpace(mode), "all"),
	)

	return nil
}

// addYAMLSchemaComment prefers an explicit editor URL over file-based inference.
func addYAMLSchemaComment(content, schemaBytes []byte, sourcePath, override string) []byte {
	schemaURL := strings.TrimSpace(override)
	if schemaURL == "" {
		sourcePath = strings.TrimSpace(sourcePath)
		if sourcePath == "" || sourcePath == "(stdin)" {
			return content
		}

		schemaURL = firstNonEmpty(sourceurl.RawFile(schemaString(schemaBytes, "$id", "id"), sourcePath), sourcePath)
	}

	schemaURL = strings.NewReplacer("\r", "", "\n", "", "\\", "/").Replace(schemaURL)

	return append([]byte("# yaml-language-server: $schema="+schemaURL+"\n\n"), content...)
}

// toExampleOptions converts CLI options to schemadoc example options.
func toExampleOptions(
	mode schemadoc.ExampleMode,
	format schemadoc.ExampleFormat,
	options exampleOutputOptions,
) schemadoc.ExampleOptions {
	result := schemadoc.ExampleOptions{
		Mode:           mode,
		Format:         format,
		JSONIndent:     options.JSON.Indent,
		JSONIndentType: options.JSON.IndentType,
		JSONMinify:     options.JSON.Minify,
		YAMLIndent:     options.YAML.Indent,
	}
	if options.YAML.Comments != nil {
		comments := options.YAML.Comments
		result.YAMLComments = &schemadoc.YAMLCommentPolicy{
			Titles:        new(comments.Titles),
			Descriptions:  new(comments.Descriptions),
			Defaults:      new(comments.Defaults),
			Enums:         new(comments.Enums),
			Examples:      schemadoc.YAMLCommentExamples(comments.Examples),
			ExampleFormat: schemadoc.YAMLCommentFormat(comments.Format),
			Spacing:       schemadoc.YAMLCommentSpacing(comments.Spacing),
		}
	}

	return result
}

// yamlOutputFromFlags converts shared CLI YAML flags to renderer options.
func yamlOutputFromFlags(flags yamlExampleFlags) yamlOutputOptions {
	return yamlOutputOptions{
		Indent: flags.Indent,
		Comments: &yamlCommentOptions{
			Titles:       !flags.NoTitles,
			Descriptions: !flags.NoDescriptions,
			Defaults:     !flags.NoDefaults,
			Enums:        !flags.NoEnums,
			Examples:     flags.CommentExamples,
			Format:       flags.CommentFormat,
			Spacing:      flags.CommentSpacing,
		},
	}
}

// formatJSONOutput applies JSON indentation/minify settings to JSON bytes.
func formatJSONOutput(content []byte, options jsonOutputOptions) ([]byte, error) {
	var decoded any

	if err := decodeJSONWithNumbers(content, &decoded); err != nil {
		return nil, err
	}

	exampleOptions := schemadoc.ExampleOptions{
		JSONIndent:     options.Indent,
		JSONIndentType: options.IndentType,
		JSONMinify:     options.Minify,
	}

	return marshalJSONValue(decoded, exampleOptions)
}

// marshalJSONValue serializes JSON value with configured formatting.
func marshalJSONValue(value any, options schemadoc.ExampleOptions) ([]byte, error) {
	if options.JSONMinify {
		return json.Marshal(value)
	}

	indentSize := options.JSONIndent
	if indentSize < 1 {
		indentSize = 2
	}

	indent := strings.Repeat(" ", indentSize)
	if strings.EqualFold(strings.TrimSpace(options.JSONIndentType), "tab") {
		indent = strings.Repeat("\t", indentSize)
	}

	var out bytes.Buffer

	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", indent)

	if err := encoder.Encode(value); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// formatSchemaOutput formats schema output as JSON or YAML by output path extension.
func formatSchemaOutput(
	content []byte,
	outputPath string,
	options jsonOutputOptions,
) ([]byte, error) {
	if isYAMLOutputPath(outputPath) {
		return formatYAMLOutputFromJSON(content, options.Indent)
	}

	return formatJSONOutput(content, options)
}

// isYAMLOutputPath reports whether output path extension selects YAML format.
func isYAMLOutputPath(path string) bool {
	extension := strings.ToLower(strings.TrimSpace(filepath.Ext(path)))

	return extension == ".yaml" || extension == ".yml"
}

// formatYAMLOutputFromJSON converts JSON schema bytes to YAML with configured indentation.
func formatYAMLOutputFromJSON(content []byte, indent int) ([]byte, error) {
	var decoded any

	if err := decodeJSONWithNumbers(content, &decoded); err != nil {
		return nil, err
	}

	if indent < 1 {
		indent = 2
	}

	decoded, err := normalizeJSONNumbersForYAML(decoded)
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer

	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(indent)

	if err := encoder.Encode(decoded); err != nil {
		return nil, err
	}

	if err := encoder.Close(); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// runSchemaToDocBytes renders docs from schema bytes and writes result.
func (runner *cliRunner) runSchemaToDocBytes(
	schemaBytes []byte,
	sourcePath string,
	request *markdownRenderRequest,
) error {
	rendered, err := runner.renderSchemaToDoc(schemaBytes, sourcePath, request)
	if err != nil {
		return err
	}

	return writeString(
		runner.stdout,
		request.OutputPath,
		rendered,
		"markdown",
	)
}

// renderSchemaToDoc renders docs from schema payload.
func (runner *cliRunner) renderSchemaToDoc(
	schemaBytes []byte,
	sourcePath string,
	request *markdownRenderRequest,
) (string, error) {
	draftURI := schemaString(schemaBytes, "$schema")
	draft := schemadoc.DetectDraft(draftURI)

	if strings.TrimSpace(draftURI) == "" {
		_, _ = fmt.Fprintln(
			runner.stderr,
			"warning: schema has no $schema value; draft support is unknown",
		)
	} else if !draft.Supported {
		_, _ = fmt.Fprintf(
			runner.stderr,
			"warning: unsupported $schema value %q\n",
			draftURI,
		)
	}

	mode, format, err := parseMarkdownExampleOptions(
		request.ExampleMode,
		request.ExampleFmt,
	)
	if err != nil {
		return "", err
	}

	options := schemadoc.Options{
		Title:                request.Title,
		Description:          request.Description,
		SourcePath:           firstNonEmpty(strings.TrimSpace(request.SourcePath), sourcePath),
		SourceRawPath:        strings.TrimSpace(request.SourceRawPath),
		TemplateName:         request.TemplateName,
		ListMarker:           request.ListMarker,
		HideExtraKeywords:    request.HideExtraKeywords,
		ShowInternalKeywords: request.ShowInternalKeywords,
		WrapWidth:            request.WrapWidth,
		AutoGeneratedNote:    fmt.Sprintf("Generated by %s ; do not edit this file directly.", URL),
	}
	if format != "" {
		example := toExampleOptions(mode, format, request.ExampleOut)
		options.Example = &example
	}

	if request.Footer {
		options.FooterToolName = "schemadoc"
		options.FooterToolURL = URL
		options.FooterVersion = Version
		options.FooterCommit = Commit
	}

	if request.TemplatePath != "" {
		customTemplate, err := os.ReadFile(request.TemplatePath)
		if err != nil {
			return "", fmt.Errorf("read template file %q: %w", request.TemplatePath, err)
		}

		options.TemplateText = string(customTemplate)
	}

	rendered, err := schemadoc.Render(schemaBytes, options)
	if err != nil {
		return "", err
	}

	return rendered, nil
}

// parseMarkdownExampleOptions parses optional markdown embedded example options.
func parseMarkdownExampleOptions(
	modeRaw,
	formatRaw string,
) (schemadoc.ExampleMode, schemadoc.ExampleFormat, error) {
	formatRaw = strings.TrimSpace(formatRaw)
	if formatRaw == "" {
		return "", "", nil
	}

	mode, err := parseExampleMode(modeRaw)
	if err != nil {
		return "", "", err
	}

	format, err := parseExampleFormat(formatRaw)
	if err != nil {
		return "", "", err
	}

	return mode, format, nil
}

// schemaString returns the first non-empty string keyword in priority order.
func schemaString(schemaBytes []byte, keys ...string) string {
	var root map[string]any

	if err := decodeJSONWithNumbers(schemaBytes, &root); err != nil {
		return ""
	}

	for _, key := range keys {
		if value, ok := root[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}
