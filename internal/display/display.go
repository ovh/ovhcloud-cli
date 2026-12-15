// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

//go:build !(js && wasm)

package display

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"text/template"

	"github.com/PaesslerAG/gval"
	fxdisplay "github.com/amstuta/fx/display"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/ghodss/yaml"
	"github.com/ovh/ovhcloud-cli/internal/filters"
	"gopkg.in/ini.v1"
)

const (
	maxCellWidth = 75
)

var (
	ExitFunc = os.Exit
)

func renderCustomFormat(value any, format string) error {
	ev, err := gval.Full(filters.AdditionalEvaluators...).NewEvaluable(format)
	if err != nil {
		return fmt.Errorf("invalid format given: %w", err)
	}

	// reflect.ValueOf rather than a type assertion: the table commands hand
	// over []map[string]any, but a value relayed from the API (api call) is
	// decoded JSON, so an array arrives as []any, possibly of plain strings.
	// The assertion panicked on it.
	switch rv := reflect.ValueOf(value); rv.Kind() {
	case reflect.Slice:
		var output strings.Builder
		for i := range rv.Len() {
			out, err := ev(context.Background(), rv.Index(i).Interface())
			if err != nil {
				return fmt.Errorf("couldn't extract data according to given format: %w", err)
			}

			formatted, err := formatCustomValue(out)
			if err != nil {
				return fmt.Errorf("error marshalling result: %w", err)
			}
			output.WriteString(formatted)
			output.WriteString("\n")
		}
		ResultString = output.String()
		fmt.Print(ResultString)
	default:
		out, err := ev(context.Background(), value)
		if err != nil {
			return fmt.Errorf("couldn't extract data according to given format: %w", err)
		}

		formatted, err := formatCustomValue(out)
		if err != nil {
			return fmt.Errorf("error marshalling result: %w", err)
		}
		ResultString = formatted
		fmt.Print(formatted)
	}

	return nil
}

func RenderTable(values []map[string]any, columnsToDisplay []string, outputFormat *OutputFormat) {
	// A nil slice marshals to null, so an empty list would change the shape of
	// the output instead of emptying it.
	if values == nil {
		values = []map[string]any{}
	}

	switch {
	case outputFormat.CustomFormat() != "":
		if err := renderCustomFormat(values, outputFormat.CustomFormat()); err != nil {
			exitError("error rendering custom format: %s", err)
		}
		return
	case outputFormat.IsInteractive():
		displayInteractive(values)
		return
	case outputFormat.IsYaml():
		if err := prettyPrintYAML(values); err != nil {
			exitError("error displaying YAML results: %s", err)
		}
		return
	case outputFormat.IsJson():
		if err := prettyPrintJSON(values); err != nil {
			exitError("error displaying JSON results: %s", err)
		}
		return
	}

	var (
		rows        [][]string
		selectors   gval.Evaluables
		columnPaths []string
	)

	columnsTitles := make([]string, 0, len(columnsToDisplay))
	for _, col := range columnsToDisplay {
		// If column to display contains an alias, use it as column title
		colName, alias, ok := strings.Cut(col, " ")
		if ok {
			col = colName
			columnsTitles = append(columnsTitles, alias)
		} else {
			columnsTitles = append(columnsTitles, col)
		}

		// Create selector to extract value at given key
		evaluator, err := gval.Base().NewEvaluable(col)
		if err != nil {
			exitError("invalid column to display %q: %s", col, err)
		}
		selectors = append(selectors, evaluator)
		columnPaths = append(columnPaths, col)
	}

	// Extract values to display
	for _, value := range values {
		var row []string
		for i, selector := range selectors {
			val, err := selector(context.Background(), value)
			if err != nil {
				// A column that goes through an absent or null object (e.g.
				// "currentState.status" while a v2 resource is CREATING) is an
				// empty cell, not a failure of the whole table.
				if !columnParentIsMissing(value, columnPaths[i]) {
					exitError("failed to select row field: %s", err)
				}
				val = nil
			}

			if val == nil {
				row = append(row, "")
				continue
			}

			// Numbers coming from an API response arrive as json.Number,
			// which the default branch prints verbatim. A float64 reaches
			// this switch only when a value is built on the client side, and
			// %.0f rounded it to the unit. FormatFloat with precision -1
			// prints the shortest representation that round-trips, and leaves
			// whole numbers integral.
			var cellValue string
			switch v := val.(type) {
			case float32:
				cellValue = strconv.FormatFloat(float64(v), 'f', -1, 32)
			case float64:
				cellValue = strconv.FormatFloat(v, 'f', -1, 64)
			case []any:
				items := make([]string, len(v))
				for i, item := range v {
					items[i] = fmt.Sprintf("%v", item)
				}
				cellValue = strings.Join(items, ", ")
			default:
				cellValue = fmt.Sprintf("%v", val)
			}

			// Truncate content if it exceeds max width
			cellValue = ansi.Truncate(cellValue, maxCellWidth, "…")
			row = append(row, cellValue)
		}

		rows = append(rows, row)
	}

	var (
		purple = lipgloss.Color("99")
		gray   = lipgloss.Color("245")

		headerStyle = lipgloss.NewStyle().Foreground(purple).Bold(true).Align(lipgloss.Center)
		cellStyle   = lipgloss.NewStyle().Padding(0, 1)
		oddRowStyle = cellStyle.Foreground(gray)
	)

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(purple)).
		StyleFunc(func(row, col int) lipgloss.Style {
			switch {
			case row == table.HeaderRow:
				return headerStyle
			default:
				return oddRowStyle
			}
		}).
		Headers(columnsTitles...).
		Rows(rows...)

	outputf("%s%s", t, "\n💡 Use option -o json or -o yaml to get the raw output with all information")
}

func RenderConfigTable(cfg *ini.File, outputformat *OutputFormat) {
	// if a custom output format is passed, it is used instead of rendering the Config Table
	if outputformat.IsJson() || outputformat.IsYaml() || outputformat.IsInteractive() || outputformat.CustomFormat() != "" {
		result := map[string]any{}
		for _, section := range cfg.Sections() {
			if section.Name() == "DEFAULT" {
				continue
			}
			sectionMap := map[string]any{}
			for _, key := range section.Keys() {
				sectionMap[key.Name()] = key.Value()
			}
			result[section.Name()] = sectionMap
		}
		OutputObject(result, "", "", outputformat)
		return
	}
	// otherwise, render the config as a table
	var (
		rows    [][]string
		columns = []string{"section", "key", "value"}
	)

	for _, section := range cfg.Sections() {
		if section.Name() == "DEFAULT" {
			continue
		}

		rows = append(rows, []string{section.Name()})
		for _, key := range section.Keys() {
			value := ansi.Truncate(key.Value(), maxCellWidth, "…")
			rows = append(rows, []string{"", key.Name(), value})
		}
	}

	var (
		purple    = lipgloss.Color("99")
		gray      = lipgloss.Color("245")
		lightGray = lipgloss.Color("241")

		headerStyle  = lipgloss.NewStyle().Foreground(purple).Bold(true).Align(lipgloss.Center)
		cellStyle    = lipgloss.NewStyle().Padding(0, 1)
		oddRowStyle  = cellStyle.Foreground(gray)
		evenRowStyle = cellStyle.Foreground(lightGray)
	)

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(purple)).
		StyleFunc(func(row, col int) lipgloss.Style {
			switch {
			case row == table.HeaderRow:
				return headerStyle
			case len(rows[row]) == 1:
				return evenRowStyle
			default:
				return oddRowStyle
			}
		}).
		Headers(columns...).
		Rows(rows...)

	outputf("%s", t)
}

func prettyPrintJSON(value any) error {
	bytesOut, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}

	outputf("%s", bytesOut)

	return nil
}

func prettyPrintYAML(value any) error {
	bytesOut, err := yaml.Marshal(value)
	if err != nil {
		return err
	}

	outputf("%s", bytesOut)

	return nil
}

func OutputObject(value map[string]any, serviceName, templateContent string, outputFormat *OutputFormat) {
	// Force JSON rendering if no template defined
	if templateContent == "" && !outputFormat.IsYaml() &&
		!outputFormat.IsInteractive() && outputFormat.CustomFormat() == "" {
		outputFormat.Output = "json"
	}

	switch {
	case outputFormat.CustomFormat() != "":
		if err := renderCustomFormat(value, outputFormat.CustomFormat()); err != nil {
			exitError("error rendering custom format: %s", err)
		}
		return
	case outputFormat.IsYaml():
		if err := prettyPrintYAML(value); err != nil {
			exitError("error displaying YAML results: %s", err)
		}
		return
	case outputFormat.IsJson():
		if err := prettyPrintJSON(value); err != nil {
			exitError("error displaying JSON results: %s", err)
		}
		return
	case outputFormat.IsInteractive():
		displayInteractive(value)
		return
	default:
		var tpl bytes.Buffer
		t := template.Must(template.New("").Funcs(funcMap).Parse(templateContent))
		err := t.Execute(&tpl, map[string]any{
			"ServiceName": serviceName,
			"Result":      value,
		})
		if err != nil {
			exitError("failed to execute template: %s", err)
		}

		// Define word wrap for the renderer.
		// Use 80 characters by default, or the terminal width if available.
		wordWrap := 80
		if termFd := os.Stdout.Fd(); term.IsTerminal(termFd) {
			if termWidth, _, _ := term.GetSize(termFd); termWidth > 0 {
				wordWrap = termWidth
			}
		}

		r, err := glamour.NewTermRenderer(
			glamour.WithAutoStyle(),
			glamour.WithPreservedNewLines(),
			glamour.WithWordWrap(wordWrap),
		)
		if err != nil {
			exitError("failed to init rendered: %s", err)
		}

		out, err := r.Render(tpl.String())
		if err != nil {
			exitError("execution failed: %s", err)
		}
		fmt.Print(out)
		ResultString = out
	}
}

func displayInteractive(value any) {
	bytes, err := json.Marshal(value)
	if err != nil {
		exitError("error preparing interactive output: %s", err)
	}
	fxdisplay.Display(bytes, "")
}

func exitError(message string, params ...any) {
	resultString := fmt.Sprintf("🛑 "+message, params...)
	fmt.Println(resultString)
	ResultError = errors.New(resultString)
	ExitFunc(1)
}

func outputf(message string, params ...any) {
	ResultString = fmt.Sprintf(message, params...)
	fmt.Println(ResultString)
}

func OutputWithFormat(msg *OutputMessage, outputFormat *OutputFormat) {
	switch {
	case outputFormat.CustomFormat() != "":
		data, err := json.Marshal(msg)
		if err != nil {
			exitError("error marshalling message: %s", err)
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			exitError("error unmarshalling message: %s", err)
		}

		if err := renderCustomFormat(m, outputFormat.CustomFormat()); err != nil {
			exitError("error rendering custom format: %s", err)
		}

	case outputFormat.IsYaml():
		if err := prettyPrintYAML(msg); err != nil {
			exitError("error displaying YAML results: %s", err)
		}

	case outputFormat.IsJson():
		if err := prettyPrintJSON(msg); err != nil {
			exitError(err.Error())
		}

	case outputFormat.IsInteractive():
		displayInteractive(msg)

	default:
		outputf("%s", msg.Message)
	}

	if msg.Error {
		ResultError = errors.New(msg.Message)
		ExitFunc(1)
	} else if msg.Warning {
		ResultError = errors.New(msg.Message)
		ExitFunc(0)
	}
}

// OutputRaw renders a value the CLI did not compose: the answer of an endpoint,
// as the API worded it.
//
// It exists because OutputWithFormat renders an OutputMessage — a message, a
// couple of flags and a details field — which is the right envelope for
// something this CLI is saying and the wrong one for something it is only
// relaying. Through that envelope a caller reads `.details.datacenter` for a
// field the API documents as `.datacenter`, a custom format resolves against
// the wrapper, and the default branch prints the (empty) message instead of the
// answer.
//
// With no -o it prints JSON rather than nothing: a raw API value has no
// human-facing form to fall back on, and JSON is what the endpoint's own
// documentation shows.
func OutputRaw(value any, outputFormat *OutputFormat) {
	switch {
	case outputFormat.CustomFormat() != "":
		if err := renderCustomFormat(value, outputFormat.CustomFormat()); err != nil {
			exitError("error rendering custom format: %s", err)
		}
	case outputFormat.IsYaml():
		if err := prettyPrintYAML(value); err != nil {
			exitError("error displaying YAML results: %s", err)
		}
	case outputFormat.IsInteractive():
		displayInteractive(value)
	default:
		if err := prettyPrintJSON(value); err != nil {
			exitError("error displaying JSON results: %s", err)
		}
	}
}

func OutputInfo(outputFormat *OutputFormat, details any, message string, params ...any) {
	OutputWithFormat(&OutputMessage{
		Message: fmt.Sprintf(message, params...),
		Details: details,
	}, outputFormat)
}

func OutputError(outputFormat *OutputFormat, message string, params ...any) {
	resultString := fmt.Sprintf("🛑 "+message, params...)
	OutputWithFormat(&OutputMessage{
		Message: resultString,
		Error:   true,
	}, outputFormat)
}

func OutputWarning(outputFormat *OutputFormat, message string, params ...any) {
	resultString := fmt.Sprintf("🟠 "+message, params...)
	OutputWithFormat(&OutputMessage{
		Message: resultString,
		Warning: true,
	}, outputFormat)
}
