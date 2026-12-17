// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/woozymasta/schemadoc"
	"github.com/woozymasta/schemadoc/cmd/schemadoc/internal/buildcfg"
	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/merge"
	"github.com/woozymasta/schemadoc/modschema"
)

// defaultBuildConfigPath names the job file used when no path is supplied.
const defaultBuildConfigPath = "schemadoc.build.yaml"

// Execute runs build subcommand.
func (command *buildCommand) Execute(_ []string) error {
	configPath := resolveBuildConfigPath(command.Args.ConfigPath)
	command.runner.logf(
		"build: config=%s index=%d check=%t",
		configPath,
		command.ConfigIndex,
		command.Check,
	)

	if err := command.runner.runConfig(
		configPath,
		command.ConfigIndex,
		command.Check,
		command.ExpandEnv,
	); err != nil {
		return err
	}

	command.runner.logf("build: ok")

	return nil
}

// resolveBuildConfigPath resolves explicit path or default build config path.
func resolveBuildConfigPath(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed != "" {
		return trimmed
	}

	return defaultBuildConfigPath
}

// runConfig executes selected config documents from config file.
func (runner *cliRunner) runConfig(configPath string, configIndex int, check, expandEnv bool) error {
	loadedConfigs, err := loadBuildConfig(configPath, configIndex, expandEnv)
	if err != nil {
		return err
	}

	if len(loadedConfigs) > 1 {
		if err := checkBuildPaths(loadedConfigs); err != nil {
			return err
		}
	}

	local := *runner
	local.configPath = configPath
	runner = &local

	var generator modschema.Generator

	for index, loadedConfig := range loadedConfigs {
		loadedConfig.Check = check || loadedConfig.Check
		docNumber := index + 1

		if configIndex > 0 {
			docNumber = configIndex
		}

		if err := runner.runLoadedConfig(docNumber, loadedConfig, &generator); err != nil {
			return err
		}
	}

	return nil
}

// runLoadedConfig executes one pipeline document in deterministic stage order.
func (runner *cliRunner) runLoadedConfig(
	docNumber int,
	loadedConfig buildcfg.Config,
	generator *modschema.Generator,
) error {
	if err := validateBuildConfigStages(loadedConfig); err != nil {
		return fmt.Errorf("config doc %d: %w", docNumber, err)
	}

	schemaPath := strings.TrimSpace(loadedConfig.Schema)
	if schemaPath == "" {
		return fmt.Errorf("config doc %d: schema is required", docNumber)
	}

	job := &buildOutputs{
		schema: schemaPath,
		inputs: buildInputs(runner.configPath, &loadedConfig),
	}
	local := *runner
	local.outputs = job
	runner = &local

	var (
		mergeInput  []byte
		baseOptions modschema.Source
	)

	if loadedConfig.Mod2Schema != nil {
		stage := loadedConfig.Mod2Schema
		moduleOptions := moduleOptionsFromBuild(stage)

		if stage.Examples != "" {
			examples, err := loadExamples(stage.Examples)
			if err != nil {
				return fmt.Errorf("config doc %d examples: %w", docNumber, err)
			}

			moduleOptions.Examples = examples
		}

		baseOptions = moduleOptions

		if loadedConfig.Check {
			if err := validateModuleReferenceForCheck(moduleOptions.Module); err != nil {
				return fmt.Errorf("config doc %d stage mod2schema: %w", docNumber, err)
			}
		}

		// A merged output contains only the final schema.
		// Check the generated input in memory so the merge never sees the previous build's output.
		content, err := generateBuildSchema(
			generator, &moduleOptions, schemaPath, jsonOutputFromBuild(stage.JSON),
		)
		if err != nil {
			return fmt.Errorf("config doc %d stage mod2schema: %w", docNumber, err)
		}

		if loadedConfig.Merge != nil {
			mergeInput = content
		} else {
			err = runner.emitBuild(schemaPath, content, "schema", loadedConfig.Check)
		}

		if err != nil {
			return fmt.Errorf("config doc %d stage mod2schema: %w", docNumber, err)
		}

		runner.logf(
			"build: doc=%d stage=mod2schema output=%s status=ok",
			docNumber,
			schemaPath,
		)
	}

	if loadedConfig.Mod2Doc != nil {
		stage := loadedConfig.Mod2Doc

		request, err := docRenderRequestFromBuild(schemaPath, &stage.Schema2DocStage)
		if err != nil {
			return fmt.Errorf("config doc %d stage mod2doc output path: %w", docNumber, err)
		}

		if request.SourcePath == "" {
			request.SourcePath = schemaPath
		}

		moduleOptions := baseOptions
		moduleOptions.Comments = modschema.CommentMode(stage.Comments)

		if err := runner.runModuleToDocForBuild(
			generator, &moduleOptions, request, loadedConfig.Check,
		); err != nil {
			return fmt.Errorf("config doc %d stage mod2doc: %w", docNumber, err)
		}

		runner.logf(
			"build: doc=%d stage=mod2doc output=%s status=ok",
			docNumber, request.OutputPath,
		)
	}

	if loadedConfig.Mod2JSON != nil {
		stage := loadedConfig.Mod2JSON
		output := resolveBuildExampleOutputPath(schemaPath, stage.Output, "json")
		options := baseOptions

		if err := runner.runModuleToExampleForBuild(
			generator,
			&options,
			stage.Mode,
			schemadoc.ExampleFormatJSON,
			output,
			loadedConfig.Check,
			exampleOutputOptions{JSON: jsonOutputFromBuild(stage.JSON)}); err != nil {
			return fmt.Errorf("config doc %d stage mod2json: %w", docNumber, err)
		}

		runner.logf("build: doc=%d stage=mod2json output=%s status=ok", docNumber, output)
	}

	if loadedConfig.Mod2YAML != nil {
		stage := loadedConfig.Mod2YAML
		output := resolveBuildExampleOutputPath(schemaPath, stage.Output, "yaml")
		options := baseOptions
		options.Comments = modschema.CommentMode(stage.Comments)
		yamlOptions := yamlOutputFromBuild(stage.YAML)

		if yamlOptions.Comments == nil {
			yamlOptions.Comments = &yamlCommentOptions{
				Titles:       true,
				Descriptions: true,
				Defaults:     true,
				Enums:        true,
			}
		}

		if yamlOptions.Comments.Spacing == "" {
			yamlOptions.Comments.Spacing = "full"
		}

		if err := runner.runModuleToExampleForBuild(
			generator,
			&options,
			stage.Mode,
			schemadoc.ExampleFormatYAML,
			output,
			loadedConfig.Check,
			exampleOutputOptions{
				YAML:          yamlOptions,
				SourceRawPath: stage.SourceRawPath,
			},
		); err != nil {
			return fmt.Errorf("config doc %d stage mod2yaml: %w", docNumber, err)
		}

		runner.logf("build: doc=%d stage=mod2yaml output=%s status=ok", docNumber, output)
	}

	if loadedConfig.Merge != nil {
		if err := runner.RunSchemaMerge(
			schemaPath,
			loadedConfig.Merge,
			loadedConfig.Check,
			mergeInput,
		); err != nil {
			return fmt.Errorf("config doc %d stage merge: %w", docNumber, err)
		}

		runner.logf(
			"build: doc=%d stage=merge output=%s status=ok",
			docNumber,
			schemaPath,
		)
	}

	if loadedConfig.Schema2JSON != nil {
		stage := loadedConfig.Schema2JSON
		outputPath := resolveBuildExampleOutputPath(schemaPath, strings.TrimSpace(stage.Output), "json")

		if err := runner.runSchemaToExampleForBuild(
			firstNonEmpty(stage.Mode, "all"),
			"json",
			schemaPath,
			outputPath,
			loadedConfig.Check,
			exampleOutputOptions{
				JSON: jsonOutputFromBuild(stage.JSON),
			},
		); err != nil {
			return fmt.Errorf("config doc %d stage schema2json: %w", docNumber, err)
		}

		runner.logf(
			"build: doc=%d stage=schema2json output=%s status=ok",
			docNumber,
			outputPath,
		)
	}

	if loadedConfig.Schema2Doc != nil {
		request, err := docRenderRequestFromBuild(schemaPath, loadedConfig.Schema2Doc)
		if err != nil {
			return fmt.Errorf("config doc %d stage schema2doc output path: %w", docNumber, err)
		}

		if err := runner.runSchemaToDocForBuild(schemaPath, request, loadedConfig.Check); err != nil {
			return fmt.Errorf("config doc %d stage schema2doc: %w", docNumber, err)
		}

		runner.logf(
			"build: doc=%d stage=schema2doc output=%s status=ok",
			docNumber,
			request.OutputPath,
		)
	}

	if loadedConfig.Schema2YAML != nil {
		stage := loadedConfig.Schema2YAML
		outputPath := resolveBuildExampleOutputPath(schemaPath, strings.TrimSpace(stage.Output), "yaml")

		if err := runner.runSchemaToExampleForBuild(
			firstNonEmpty(stage.Mode, "all"),
			"yaml",
			schemaPath,
			outputPath,
			loadedConfig.Check,
			exampleOutputOptions{
				YAML:          yamlOutputFromBuild(stage.YAML),
				SourceRawPath: stage.SourceRawPath,
			},
		); err != nil {
			return fmt.Errorf("config doc %d stage schema2yaml: %w", docNumber, err)
		}

		runner.logf(
			"build: doc=%d stage=schema2yaml output=%s status=ok",
			docNumber,
			outputPath,
		)
	}

	if !loadedConfig.Check {
		return job.publish()
	}

	return nil
}

// runModuleToExampleForBuild generates a transient schema and checks or writes an example.
func (runner *cliRunner) runModuleToExampleForBuild(
	generator *modschema.Generator,
	options *modschema.Source,
	mode string,
	format schemadoc.ExampleFormat,
	output string,
	check bool,
	formatting exampleOutputOptions,
) error {
	schema, _, err := generator.Generate(context.Background(), *options)
	if err != nil {
		return fmt.Errorf("generate schema: %w", err)
	}

	content, err := generateModuleExample(schema, firstNonEmpty(mode, "all"), format, formatting)
	if err != nil {
		return err
	}

	return runner.emitBuild(output, content, "example", check)
}

// resolveBuildExampleOutputPath returns explicit output or schema-derived default.
func resolveBuildExampleOutputPath(schemaPath, outputPath, extension string) string {
	outputPath = strings.TrimSpace(outputPath)
	if outputPath != "" {
		return outputPath
	}

	basePath := buildSchemaBasePath(schemaPath)

	ext := "." + strings.ToLower(strings.TrimSpace(extension))
	if strings.EqualFold(basePath+ext, schemaPath) {
		return basePath + ".example" + ext
	}

	return basePath + ext
}

// resolveBuildDocOutputPath returns explicit output or metadata-based default.
func resolveBuildDocOutputPath(schemaPath, outputPath, templateName, templatePath string) (string, error) {
	outputPath = strings.TrimSpace(outputPath)
	if outputPath != "" {
		return outputPath, nil
	}

	extension, err := resolveTemplateOutputExtension(templateName, templatePath)
	if err != nil {
		return "", err
	}

	if extension == "" {
		if strings.TrimSpace(templatePath) != "" {
			return "", errors.New("custom template must declare output.extension when output path is empty")
		}

		return "", errors.New("template must declare output.extension when output path is empty")
	}

	basePath := buildSchemaBasePath(schemaPath)
	suffix := ""

	if strings.TrimSpace(templatePath) == "" {
		name := strings.ToLower(strings.TrimSpace(templateName))
		if name == "" {
			name = "list"
		}

		switch name {
		case "table":
			suffix = ".table"

		case "list":
			suffix = ".list"
		}
	}

	return basePath + suffix + extension, nil
}

// resolveTemplateOutputExtension reads metadata from a builtin or custom template.
func resolveTemplateOutputExtension(templateName, templatePath string) (string, error) {
	var (
		source []byte
		err    error
	)

	if strings.TrimSpace(templatePath) != "" {
		source, err = os.ReadFile(templatePath)
		if err != nil {
			return "", fmt.Errorf("read template file %q: %w", templatePath, err)
		}
	} else {
		name := strings.TrimSpace(templateName)
		if name == "" {
			name = "list"
		}

		text, builtinErr := schemadoc.BuiltinTemplate(name)
		if builtinErr != nil {
			return "", builtinErr
		}

		source = []byte(text)
	}

	return schemadoc.TemplateOutputExtension(string(source))
}

// buildSchemaBasePath strips extension from schema path for derived outputs.
func buildSchemaBasePath(schemaPath string) string {
	schemaPath = strings.TrimSpace(schemaPath)
	extension := filepath.Ext(schemaPath)

	if extension == "" {
		return schemaPath
	}

	return strings.TrimSuffix(schemaPath, extension)
}

// validateModuleReferenceForCheck rejects non-deterministic module refs in check mode.
func validateModuleReferenceForCheck(module string) error {
	module = strings.TrimSpace(module)
	if strings.EqualFold(module, "") {
		module = "."
	}

	if strings.HasSuffix(strings.ToLower(module), "@latest") {
		return errors.New("module version @latest is not allowed in check mode")
	}

	return nil
}

// RunSchemaMerge executes merge stage over one working schema.
func (runner *cliRunner) RunSchemaMerge(
	schemaPath string,
	stage *buildcfg.MergeStage,
	check bool,
	input []byte,
) error {
	if stage == nil {
		return nil
	}

	plan := schemaMergePlan{
		SourcePath:           strings.TrimSpace(schemaPath),
		TargetPath:           strings.TrimSpace(schemaPath),
		Check:                check,
		InPlace:              true,
		PruneUnreachableDefs: stage.PruneUnreachableDefs,
		Actions: make(
			[]merge.Action,
			0,
			len(stage.Patches)+len(stage.Imports)*8,
		),
	}

	for index, patch := range stage.Patches {
		action := merge.Action{
			Type:          merge.NodeOp(patch.Op.Node),
			SourcePath:    strings.TrimSpace(patch.File),
			SourcePointer: strings.TrimSpace(patch.Source),
			TargetPointer: strings.TrimSpace(patch.Target),
			ObjectOp:      merge.ObjectOp(patch.Op.Object),
			ArrayOp:       merge.ArrayOp(patch.Op.Array),
		}
		if strings.TrimSpace(action.SourcePath) == "" {
			return fmt.Errorf("merge.patches[%d].file is required", index)
		}

		plan.Actions = append(plan.Actions, action)
	}

	imports, err := buildImports(stage.Imports)
	if err != nil {
		return err
	}

	plan.Imports = imports

	return runner.executeSchemaMergePlan(&plan, input)
}

// buildImports validates import sources before the merge reads its input.
func buildImports(imports []buildcfg.MergeImport) ([]merge.DefsImport, error) {
	if len(imports) == 0 {
		return nil, nil
	}

	mergeImports := make([]merge.DefsImport, 0, len(imports))
	for index, item := range imports {
		sourcePath := strings.TrimSpace(item.File)
		if sourcePath == "" {
			return nil, fmt.Errorf("merge.imports[%d].file is required", index)
		}

		mergeImports = append(mergeImports, merge.DefsImport{
			SourcePath: strings.TrimSpace(item.File),
			SourceDefs: strings.TrimSpace(item.SourceDefs),
			TargetDefs: strings.TrimSpace(item.TargetDefs),
			Rename:     mergeRenameFromBuild(item.Rename),
			Conflict:   merge.ImportConflict(item.Conflict),
		})
	}

	return mergeImports, nil
}

// generateBuildSchema formats the same intermediate bytes for writes and merge checks.
func generateBuildSchema(
	generator *modschema.Generator,
	options *modschema.Source,
	outputPath string,
	jsonOptions jsonOutputOptions,
) ([]byte, error) {
	content, _, err := generator.Generate(context.Background(), *options)
	if err != nil {
		return nil, fmt.Errorf("generate schema: %w", err)
	}

	formatted, err := formatSchemaOutput(content, outputPath, jsonOptions)
	if err != nil {
		return nil, fmt.Errorf("format schema: %w", err)
	}

	return formatted, nil
}

// runSchemaToExampleForBuild runs schema2json/yaml stage in write/check mode.
func (runner *cliRunner) runSchemaToExampleForBuild(
	mode string,
	format string,
	inputPath string,
	outputPath string,
	check bool,
	options exampleOutputOptions,
) error {
	schemaBytes, sourcePath, err := runner.readBuildSchema(inputPath)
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
		return fmt.Errorf("generate %s %s example: %w", selectedMode, selectedFormat, err)
	}

	if selectedFormat == schemadoc.ExampleFormatYAML {
		content = addYAMLSchemaComment(content, schemaBytes, sourcePath, options.SourceRawPath)
	}

	return runner.emitBuild(outputPath, content, "example", check)
}

// runSchemaToDocForBuild runs schema2doc stage in write/check mode.
func (runner *cliRunner) runSchemaToDocForBuild(
	inputPath string,
	request *markdownRenderRequest,
	check bool,
) error {
	schemaBytes, sourcePath, err := runner.readBuildSchema(inputPath)
	if err != nil {
		return fmt.Errorf("read schema input: %w", err)
	}

	return runner.runSchemaToDocBytesForBuild(schemaBytes, sourcePath, request, check)
}

// runModuleToDocForBuild generates a transient schema and renders it in write/check mode.
func (runner *cliRunner) runModuleToDocForBuild(
	generator *modschema.Generator,
	options *modschema.Source,
	request *markdownRenderRequest,
	check bool,
) error {
	schemaBytes, sourcePath, err := generator.Generate(context.Background(), *options)
	if err != nil {
		return fmt.Errorf("generate schema: %w", err)
	}

	return runner.runSchemaToDocBytesForBuild(schemaBytes, sourcePath, request, check)
}

// runSchemaToDocBytesForBuild shares rendering and output checks for both doc stages.
func (runner *cliRunner) runSchemaToDocBytesForBuild(
	schemaBytes []byte,
	sourcePath string,
	request *markdownRenderRequest,
	check bool,
) error {
	rendered, err := runner.renderSchemaToDoc(
		schemaBytes,
		sourcePath,
		request,
	)
	if err != nil {
		return err
	}

	return runner.emitBuild(request.OutputPath, []byte(rendered), "markdown", check)
}

// moduleOptionsFromBuild converts inherited source and source analysis settings.
func moduleOptionsFromBuild(stage *buildcfg.Mod2SchemaStage) modschema.Source {
	return modschema.Source{
		Module:   stage.Module,
		Package:  stage.Package,
		Comments: modschema.CommentMode(stage.Comments),
		Options: goschema.Options{
			Type:      stage.Type,
			KeyNamer:  stage.KeyNamer,
			TypeNamer: goschema.TypeNamerMode(stage.TypeNamer),
			RootID:    stage.RootID,
			Tags:      goschema.TagMode(stage.Tags),
		},
	}
}

// docRenderRequestFromBuild shares render settings and path derivation for both doc stages.
func docRenderRequestFromBuild(
	schemaPath string,
	stage *buildcfg.Schema2DocStage,
) (*markdownRenderRequest, error) {
	outputPath, err := resolveBuildDocOutputPath(
		schemaPath,
		strings.TrimSpace(stage.Output),
		strings.TrimSpace(stage.Template),
		strings.TrimSpace(stage.TemplateFile),
	)
	if err != nil {
		return nil, err
	}

	return &markdownRenderRequest{
		TemplateName:         strings.TrimSpace(stage.Template),
		TemplatePath:         strings.TrimSpace(stage.TemplateFile),
		Title:                strings.TrimSpace(stage.Title),
		Description:          strings.TrimSpace(stage.Description),
		SourcePath:           strings.TrimSpace(stage.SourcePath),
		SourceRawPath:        strings.TrimSpace(stage.SourceRawPath),
		ListMarker:           strings.TrimSpace(stage.ListMarker),
		WrapWidth:            stage.Wrap,
		HideExtraKeywords:    stage.HideExtraKeywords,
		ShowInternalKeywords: stage.ShowInternalKeywords,
		Footer:               stage.Footer,
		ExampleMode:          strings.TrimSpace(stage.Mode),
		ExampleFmt:           strings.TrimSpace(stage.Format),
		OutputPath:           outputPath,
		ExampleOut: exampleOutputOptions{
			JSON: jsonOutputFromBuild(stage.JSON),
			YAML: yamlOutputFromBuild(stage.YAML),
		},
	}, nil
}

// jsonOutputFromBuild converts optional build JSON options to runtime options.
func jsonOutputFromBuild(options *buildcfg.JSONOutputOptions) jsonOutputOptions {
	if options == nil {
		return jsonOutputOptions{}
	}

	return jsonOutputOptions{
		Indent:     options.Indent,
		IndentType: options.IndentType,
		Minify:     options.Minify,
	}
}

// yamlOutputFromBuild converts optional build YAML options to runtime options.
func yamlOutputFromBuild(options *buildcfg.YAMLOutputOptions) yamlOutputOptions {
	if options == nil {
		return yamlOutputOptions{}
	}

	result := yamlOutputOptions{Indent: options.Indent}
	if options.Comments != nil {
		comments := options.Comments
		result.Comments = &yamlCommentOptions{
			Titles:       boolValue(comments.Titles),
			Descriptions: boolValue(comments.Descriptions),
			Defaults:     boolValue(comments.Defaults),
			Enums:        boolValue(comments.Enums),
			Examples:     comments.Examples,
			Format:       comments.ExampleFormat,
			Spacing:      comments.Spacing,
		}
	}

	return result
}

// boolValue returns an optional configuration value or the documented true default.
func boolValue(value *bool) bool {
	if value == nil {
		return true
	}

	return *value
}

// mergeRenameFromBuild converts optional build rename options to merge API options.
func mergeRenameFromBuild(options *buildcfg.MergeImportRename) merge.DefsImportRename {
	if options == nil {
		return merge.DefsImportRename{}
	}

	return merge.DefsImportRename{
		Mode:  merge.RenameMode(options.Mode),
		Value: strings.TrimSpace(options.Value),
	}
}

// loadExamples treats a sequence as one array example, never as alternative samples.
func loadExamples(path string) (map[string][]any, error) {
	input, err := merge.DecodeFile(path)
	if err != nil {
		return nil, err
	}

	fields, ok := input.(map[string]any)
	if !ok {
		return nil, errors.New("expected a mapping of Definition.property to example values")
	}

	out := make(map[string][]any, len(fields))
	for name, item := range fields {
		out[name] = []any{item}
	}

	return out, nil
}
