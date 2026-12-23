// Package templateengine renders Go text templates with Sprig functions and recursive pattern includes.
package templateengine

import (
	"bytes"
	"do3b/xltemplate/api/utils"
	"fmt"
	"log/slog"
	"text/template"

	"github.com/Masterminds/sprig/v3"
)

// TemplateEngine holds the source template, variables, and pattern files used to render output.
type TemplateEngine struct {
	TemplateName string
	Variables    map[string]any
	Source       string
	Patterns     []string
}

// NewTemplateEngine creates a new TemplateEngine configured with the given source, variables, and pattern files.
func NewTemplateEngine(
	templateName string, variables map[string]any, source string, patterns []string,
) *TemplateEngine {
	return &TemplateEngine{
		TemplateName: templateName,
		Variables:    variables,
		Source:       source,
		Patterns:     patterns,
	}
}

// Parse parses the source template and any pattern files, executes the template with Variables,
// scans the rendered output for "<no value>" occurrences, and returns the rendered string.
func (te *TemplateEngine) Parse() (string, error) {
	slog.Debug("Loading variables from file", "variables", te.Variables)
	slog.Debug("Loading source file", "source", te.Source)
	slog.Debug("Loading patterns", "patterns", te.Patterns)

	tpl := template.New(te.TemplateName)
	funcMap := template.FuncMap{
		"include": func(name string, data any) (string, error) {
			var buf bytes.Buffer
			if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
				slog.Error("Error executing included template", "template", name, "error", err)
				return "", err
			}

			return buf.String(), nil
		},
	}

	tpl.Funcs(sprig.TxtFuncMap()).Funcs(funcMap)

	if _, err := tpl.Parse(te.Source); err != nil {
		return "", fmt.Errorf("failed to parse template %q: %w", te.TemplateName, err)
	}

	if len(te.Patterns) > 0 {
		if _, err := tpl.ParseFiles(te.Patterns...); err != nil {
			return "", fmt.Errorf("failed to parse pattern files: %w", err)
		}
	}

	var result bytes.Buffer
	if err := tpl.ExecuteTemplate(&result, te.TemplateName, te.Variables); err != nil {
		return "", fmt.Errorf("failed to execute template %q: %w", te.TemplateName, err)
	}

	rendered := result.String()
	utils.NoValueScan(rendered)

	return rendered, nil
}
