// Package build implements the xltemplate build subcommand.
package build

import (
	"do3b/xltemplate/api/loader"
	"do3b/xltemplate/api/templateengine"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"dario.cat/mergo"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
	"sigs.k8s.io/kustomize/kyaml/filesys"
)

// Options defines the configuration and CLI flags for the build command.
type Options struct {
	// Variables is the path to the YAML file containing template variables.
	Variables string `yaml:"variables"`
	// Source is the local file path or Git URL of the main template file.
	Source string `yaml:"source"`
	// Patterns is a list of local directories or Git URLs containing reusable template files.
	Patterns []string `yaml:"patterns"`
	// Output is an optional file path for the rendered output. When empty, output is written to the writer.
	Output string `yaml:"output"`
}

// NewCmdBuild creates a new build command configured with the provided filesystem and output writer.
func NewCmdBuild(fileSystem filesys.FileSystem, w io.Writer) *cobra.Command {
	opts := Options{}

	cmd := cobra.Command{
		Use:          "build [xltemplate.yaml]",
		Short:        "Build a template file",
		Long:         `Build a template file from a source file, patterns and a set of variables.`,
		Example:      `xltemplate build xltemplate.yaml`,
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			xltemplateFile := Options{}

			if len(args) > 0 && args[0] != "" {
				data, err := os.ReadFile(args[0])
				if err != nil {
					return fmt.Errorf("failed to read config file %q: %w", args[0], err)
				}

				if err := yaml.Unmarshal(data, &xltemplateFile); err != nil {
					return fmt.Errorf("failed to unmarshal config file %q: %w", args[0], err)
				}

				slog.Debug("Xltemplate file content", "xltemplateFile", xltemplateFile)
			}

			// Merge config file values into CLI options so flags take precedence and patterns append.
			if err := mergo.Merge(&opts, xltemplateFile, mergo.WithAppendSlice); err != nil {
				return fmt.Errorf("failed to merge config file with command line arguments: %w", err)
			}

			slog.Debug("Executing build command with options", "opts", opts)

			return Run(opts, fileSystem, w)
		},
	}

	cmd.Flags().StringVar(&opts.Variables, "variables", "", "variables YAML file")
	cmd.Flags().StringVar(&opts.Source, "source", "", "source file path to parse")
	cmd.Flags().StringArrayVar(&opts.Patterns, "patterns", []string{}, "path to patterns directory")
	cmd.Flags().StringVar(&opts.Output, "output", "", "output file path (optional - writes to standard output otherwise)")

	return &cmd
}

// Run loads patterns, variables, and the source template specified in opts,
// renders the result, and writes it to opts.Output or w (defaulting to os.Stdout).
func Run(opts Options, fileSystem filesys.FileSystem, w io.Writer) error {
	patterns, cleanups, err := loadPatterns(opts.Patterns, fileSystem)
	defer runCleanups(cleanups)

	if err != nil {
		return err
	}

	variables, err := loadVariables(opts.Variables)
	if err != nil {
		return err
	}

	source, sourceCleanup, err := loadSource(opts.Source, fileSystem)
	if sourceCleanup != nil {
		defer sourceCleanup()
	}

	if err != nil {
		return err
	}

	templateEngine := templateengine.NewTemplateEngine(opts.Source, variables, source, patterns)

	result, err := templateEngine.Parse()
	if err != nil {
		return err
	}

	return writeOutput(opts.Output, result, w)
}

func loadPatterns(patternSpecs []string, fileSystem filesys.FileSystem) ([]string, []func(), error) {
	var (
		patterns []string
		cleanups []func()
	)

	for _, pattern := range patternSpecs {
		patternLoader, err := loader.NewLoader(loader.RestrictionNone, pattern, fileSystem)
		if err != nil {
			slog.Error("Error loading patterns", "error", err)

			return nil, cleanups, err
		}

		cleanups = append(cleanups, func() {
			if err := patternLoader.Cleanup(); err != nil {
				slog.Warn("Error cleaning up pattern loader", "error", err)
			}
		})

		files, err := readPatternDirectory(patternLoader.Root())
		if err != nil {
			slog.Error("Error reading pattern directory", "path", patternLoader.Root(), "error", err)

			return nil, cleanups, err
		}

		patterns = append(patterns, files...)
	}

	return patterns, cleanups, nil
}

func loadVariables(variablesPath string) (map[string]any, error) {
	if variablesPath == "" {
		return map[string]any{}, nil
	}

	variables, err := loadYamlFromFile(variablesPath)
	if err != nil {
		slog.Error("Error loading variables", "error", err)

		return nil, err
	}

	rawIncludes, exists := variables[":includes"]
	if !exists {
		return variables, nil
	}

	slog.Debug("Includes found in variables", ":includes", rawIncludes)

	if err := mergeIncludedVariables(variables, rawIncludes); err != nil {
		return nil, err
	}

	delete(variables, ":includes")
	slog.Debug("Merged variables", "variables", variables)

	return variables, nil
}

func mergeIncludedVariables(variables map[string]any, rawIncludes any) error {
	list, ok := rawIncludes.([]any)
	if !ok {
		return errors.New(":includes must be a list")
	}

	includedVariables := make([]map[string]any, 0, len(list))

	for _, item := range list {
		includePath, ok := item.(string)
		if !ok {
			return fmt.Errorf(":includes entry must be a string, got %T", item)
		}

		includedVariable, err := loadYamlFromFile(includePath)
		if err != nil {
			slog.Error("Error loading included variables", "file", includePath, "error", err)

			return err
		}

		includedVariables = append(includedVariables, includedVariable)
	}

	for _, includedVariable := range includedVariables {
		if err := mergo.Merge(&variables, includedVariable); err != nil {
			return fmt.Errorf("failed to merge included variables: %w", err)
		}
	}

	return nil
}

func loadSource(sourceSpec string, fileSystem filesys.FileSystem) (string, func(), error) {
	if sourceSpec == "" {
		return "", nil, nil
	}

	sourceLoader, err := loader.NewLoader(loader.RestrictionNone, sourceSpec, fileSystem)
	if err != nil {
		return "", nil, err
	}

	cleanup := func() {
		if err := sourceLoader.Cleanup(); err != nil {
			slog.Warn("Error cleaning up source loader", "error", err)
		}
	}

	b, err := sourceLoader.Load(sourceLoader.FilePath)
	if err != nil {
		return "", cleanup, err
	}

	return string(b), cleanup, nil
}

func writeOutput(outputPath, result string, w io.Writer) error {
	if outputPath != "" {
		slog.Info("Writing to file", "file", outputPath)

		if err := os.WriteFile(outputPath, []byte(result), 0o600); err != nil {
			return fmt.Errorf("failed to write output file %q: %w", outputPath, err)
		}

		return nil
	}

	if w == nil {
		w = os.Stdout
	}

	if _, err := io.WriteString(w, result); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	return nil
}

func runCleanups(cleanups []func()) {
	for _, cleanup := range slices.Backward(cleanups) {
		cleanup()
	}
}

func readPatternDirectory(root string) ([]string, error) {
	var parsedFiles []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}

			return nil
		}

		parsedFiles = append(parsedFiles, path)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return parsedFiles, nil
}

func loadYamlFromFile(filePath string) (map[string]any, error) {
	//nolint:gosec // filePath is a user-supplied variables file or :includes entry.
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	var result map[string]any
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal YAML: %w", err)
	}

	if result == nil {
		return map[string]any{}, nil
	}

	normalized, ok := normalizeYAMLValue(result).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected map at root of %q", filePath)
	}

	return normalized, nil
}

// normalizeYAMLValue recursively converts map[any]any values into map[string]any
// so decoded YAML structures work cleanly with mergo and Go templates.
func normalizeYAMLValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		res := make(map[string]any, len(x))
		for k, val := range x {
			res[k] = normalizeYAMLValue(val)
		}

		return res
	case map[any]any:
		res := make(map[string]any, len(x))
		for k, val := range x {
			res[fmt.Sprint(k)] = normalizeYAMLValue(val)
		}

		return res
	case []any:
		res := make([]any, len(x))
		for i, val := range x {
			res[i] = normalizeYAMLValue(val)
		}

		return res
	default:
		return v
	}
}
