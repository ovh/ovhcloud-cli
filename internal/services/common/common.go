// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package common

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"dario.cat/mergo"
	"github.com/ovh/ovhcloud-cli/internal/display"
	"github.com/ovh/ovhcloud-cli/internal/editor"
	filtersLib "github.com/ovh/ovhcloud-cli/internal/filters"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	httpLib "github.com/ovh/ovhcloud-cli/internal/http"
	"github.com/ovh/ovhcloud-cli/internal/openapi"
	"github.com/ovh/ovhcloud-cli/internal/utils"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	//go:embed templates/service_info.tmpl
	ServiceInfoTemplate string

	ServiceInfoSpec struct {
		Renew struct {
			Automatic          bool `json:"automatic"`
			DeleteAtExpiration bool `json:"deleteAtExpiration"`
			Forced             bool `json:"forced"`
			ManualPayment      bool `json:"manualPayment"`
			Period             int  `json:"period"`
		} `json:"renew"`
	}
)

func ManageListRequest(path, idField string, columnsToDisplay, filters []string) {
	body, err := httpLib.FetchExpandedArray(path, idField)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to fetch results: %s", err)
		return
	}

	body, err = filtersLib.FilterLines(body, filters)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to filter results: %s", err)
		return
	}

	display.RenderTable(body, columnsToDisplay, &flags.OutputFormatConfig)
}

func ManageListRequestNoExpand(path string, columnsToDisplay, filters []string) {
	body, err := httpLib.FetchArray(path, "")
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to fetch results: %s", err)
		return
	}

	var objects []map[string]any
	for _, object := range body {
		objects = append(objects, object.(map[string]any))
	}

	objects, err = filtersLib.FilterLines(objects, filters)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to filter results: %s", err)
		return
	}

	display.RenderTable(objects, columnsToDisplay, &flags.OutputFormatConfig)
}

func ManageObjectRequest(path, objectID, templateContent string) {
	url := fmt.Sprintf("%s/%s", path, url.PathEscape(objectID))

	var object map[string]any
	if err := httpLib.Client.Get(url, &object); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error fetching %s: %s", url, err)
		return
	}

	display.OutputObject(object, objectID, templateContent, &flags.OutputFormatConfig)
}

// nestedValue returns the value at a dotted path (e.g. "targetSpec.name") in a
// nested map, and whether it was found. A path without a dot is a plain
// top-level key lookup (backward compatible with single-level mandatory fields).
func nestedValue(m map[string]any, path string) (any, bool) {
	var current any = m
	for _, part := range strings.Split(path, ".") {
		asMap, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = asMap[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

// isEmptyValue reports whether a value should be considered missing for the
// purpose of mandatory-field validation (nil or empty string).
func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && s == ""
}

// CreateResource creates a resource and returns the body the API answered with.
func CreateResource(cmd *cobra.Command, path, endpoint, defaultExample string,
	cliParams any, openapiSpec []byte, mandatoryFields []string) (map[string]any, error) {
	created, _, err := CreateResourceWithParameters(cmd, path, endpoint, defaultExample, cliParams, openapiSpec, mandatoryFields)
	return created, err
}

// CreateResourceWithParameters creates a resource like CreateResource does, and
// also returns the parameters that were actually sent to the API.
//
// Callers need them when the response does not describe the created object: the
// APIs that create asynchronously answer with a task, and the only way back to
// the new object is to look it up by the values that were asked for. Those
// values cannot be read back from the caller's own flag struct, because
// --from-file, --editor and piped input all fill the request without going
// through it.
func CreateResourceWithParameters(cmd *cobra.Command, path, endpoint, defaultExample string,
	cliParams any, openapiSpec []byte, mandatoryFields []string) (map[string]any, map[string]any, error) {
	parameters, err := buildResourceParameters(cmd, path, defaultExample, cliParams, openapiSpec, mandatoryFields)
	if err != nil {
		return nil, nil, err
	}

	var createdResource map[string]any
	if err := httpLib.Client.Post(endpoint, parameters, &createdResource); err != nil {
		// The parameters go back with the error too: a caller that reports what
		// it tried to create still has them.
		return nil, parameters, fmt.Errorf("error creating resource: %w", err)
	}

	return createdResource, parameters, nil
}

// buildResourceParameters assembles the body of a creation request from the
// command line flags and from whichever of --from-file, --editor or standard
// input was used, then checks that the mandatory fields are filled in.
func buildResourceParameters(cmd *cobra.Command, path, defaultExample string,
	cliParams any, openapiSpec []byte, mandatoryFields []string) (map[string]any, error) {
	// Create object from parameters given on command line
	jsonCliParameters, err := json.Marshal(cliParams)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare arguments from command line: %w", err)
	}
	var cliParameters map[string]any
	if err := json.Unmarshal(jsonCliParameters, &cliParameters); err != nil {
		return nil, fmt.Errorf("failed to parse arguments from command line: %w", err)
	}

	parameters := make(map[string]any)

	switch {
	case utils.IsInputFromPipe(): // Data given through a pipe
		var stdin []byte
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			stdin = append(stdin, scanner.Bytes()...)
		}
		if err := scanner.Err(); err != nil {
			return nil, err
		}

		if err := json.Unmarshal(stdin, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse given data: %w", err)
		}

	case flags.ParametersViaEditor: // Data given through an editor
		log.Print("Flag --editor used, all other flags will override the example values")

		examples, err := openapi.GetOperationRequestExamples(openapiSpec, path, "post", defaultExample, cliParameters)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch API call examples: %w", err)
		}

		_, choice, err := display.RunGenericChoicePicker("Please select a creation example", examples, 0)
		if err != nil {
			return nil, err
		}

		if choice == "" {
			return nil, errors.New("no example selected, exiting…")
		}

		newValue, err := editor.EditValueWithEditor([]byte(choice))
		if err != nil {
			return nil, fmt.Errorf("failed to edit parameters using editor: %w", err)
		}

		if err := json.Unmarshal(newValue, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse given parameters: %w", err)
		}

	case flags.ParametersFile != "": // Data given in a file
		log.Print("Flag --from-file used, all other flags will override the file values")

		fd, err := os.Open(flags.ParametersFile)
		if err != nil {
			return nil, fmt.Errorf("failed to open given file: %w", err)
		}
		defer fd.Close()

		if err := json.NewDecoder(fd).Decode(&parameters); err != nil {
			return nil, fmt.Errorf("failed to parse given file: %w", err)
		}
	}

	// Only merge CLI parameters with other ones if not in --editor mode.
	// In this case, the CLI parameters have already been merged with the
	// request examples coming from API schemas.
	if !flags.ParametersViaEditor {
		if err := utils.MergeMaps(parameters, cliParameters); err != nil {
			return nil, fmt.Errorf("failed to merge replace values into example: %w", err)
		}
	}

	// Check if mandatory fields are present. Field names may be dotted paths
	// (e.g. "targetSpec.name") to require a nested value, so incomplete
	// parameters are rejected client-side instead of being sent to the API.
	// The full path is kept in the error message so the user knows exactly
	// which value is missing.
	for _, field := range mandatoryFields {
		if value, ok := nestedValue(parameters, field); !ok || isEmptyValue(value) {
			return nil, fmt.Errorf("mandatory field %q is missing in the parameters\n\n%s", field, cmd.UsageString())
		}
	}

	return parameters, nil
}

func EditResource(cmd *cobra.Command, path, url string, cliParams any, openapiSpec []byte, extraFields ...map[string]any) error {
	return editResource(cmd, path, url, cliParams, openapiSpec, nil, nil, extraFields...)
}

// EditResourceWithMergeOpts is EditResource with custom merge behaviour (e.g. utils.ReplaceSlices).
// It returns the resource the API answered the PUT with, nil when there was nothing to edit.
func EditResourceWithMergeOpts(cmd *cobra.Command, path, url string, cliParams any, openapiSpec []byte, mergeOpts []func(*mergo.Config), extraFields ...map[string]any) (map[string]any, error) {
	var updated map[string]any
	if err := editResource(cmd, path, url, cliParams, openapiSpec, mergeOpts, &updated, extraFields...); err != nil {
		return nil, err
	}
	return updated, nil
}

// editResource decodes the PUT answer into result, unless it is nil: some APIs answer a PUT with no JSON.
// With --wait, it prints no success message: the caller prints the one of the end of the wait.
func editResource(cmd *cobra.Command, path, url string, cliParams any, openapiSpec []byte, mergeOpts []func(*mergo.Config), result any, extraFields ...map[string]any) error {
	// --wait changes no field, so it is not a parameter to edit
	nFlags := 0
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if f.Changed && f.Name != "wait" {
			nFlags++
		}
	})
	if nFlags == 0 {
		display.OutputInfo(&flags.OutputFormatConfig, nil, "🟠 No parameters given, nothing to edit")
		return nil
	}

	// Create object from parameters given on command line
	jsonCliParameters, err := json.Marshal(cliParams)
	if err != nil {
		return fmt.Errorf("failed to prepare arguments from command line: %w", err)
	}
	var cliParameters map[string]any
	if err := json.Unmarshal(jsonCliParameters, &cliParameters); err != nil {
		return fmt.Errorf("failed to parse arguments from command line: %w", err)
	}

	// Handle data from file if --from-file flag is used
	if flags.ParametersFile != "" {
		log.Print("Flag --from-file used, all other flags will override the file values")

		fd, err := os.Open(flags.ParametersFile)
		if err != nil {
			return fmt.Errorf("failed to open given file: %w", err)
		}
		defer fd.Close()

		var fileParameters map[string]any
		if err := json.NewDecoder(fd).Decode(&fileParameters); err != nil {
			return fmt.Errorf("failed to parse given file: %w", err)
		}

		// Merge CLI parameters with file parameters (CLI takes precedence)
		if err := utils.MergeMaps(fileParameters, cliParameters, mergeOpts...); err != nil {
			return fmt.Errorf("failed to merge CLI parameters with file parameters: %w", err)
		}

		cliParameters = fileParameters
	}

	// Fetch resource
	var object map[string]any
	if err := httpLib.Client.Get(url, &object); err != nil {
		return fmt.Errorf("error fetching resource %s: %w", url, err)
	}

	// Merge CLI parameters with the fetched object
	if err := utils.MergeMaps(object, cliParameters, mergeOpts...); err != nil {
		return fmt.Errorf("failed to merge CLI parameters into example: %w", err)
	}

	// Filter editable fields from OpenAPI spec
	editableBody, err := openapi.FilterEditableFields(
		openapiSpec,
		path,
		"put",
		object,
	)
	if err != nil {
		return fmt.Errorf("failed to extract writable properties: %w", err)
	}

	// Inject extra fields that bypass the OpenAPI filter
	for _, extra := range extraFields {
		for k, v := range extra {
			editableBody[k] = v
		}
	}

	// If editor not needed, update the resource directly
	if !flags.ParametersViaEditor {
		if err := httpLib.Client.Put(url, editableBody, result); err != nil {
			return fmt.Errorf("failed to update resource: %w", err)
		}

		if !flags.WaitForTask {
			display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Resource updated successfully")
		}

		return nil
	}

	// Format editable body
	editableOutput, err := json.MarshalIndent(editableBody, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal writable body: %w", err)
	}

	// Edit value
	updatedBody, err := editor.EditValueWithEditor(editableOutput)
	if err != nil {
		return fmt.Errorf("failed to edit properties: %w", err)
	}

	// Update API call
	if err := httpLib.Client.Put(url, json.RawMessage(updatedBody), result); err != nil {
		return fmt.Errorf("failed to update resource: %w", err)
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Resource updated successfully")
	}

	return nil
}

// PatchResource updates the resource at url with a PATCH holding only the
// parameters given on the command line. With --editor, the editable fields of
// the current resource, overridden by these parameters, are edited first.
func PatchResource(path, url string, cliParams any, openapiSpec []byte) error {
	jsonCliParameters, err := json.Marshal(cliParams)
	if err != nil {
		return fmt.Errorf("failed to prepare arguments from command line: %w", err)
	}
	var body map[string]any
	if err := json.Unmarshal(jsonCliParameters, &body); err != nil {
		return fmt.Errorf("failed to parse arguments from command line: %w", err)
	}

	if !flags.ParametersViaEditor {
		if len(body) == 0 {
			display.OutputInfo(&flags.OutputFormatConfig, nil, "🟠 No parameters given, nothing to edit")
			return nil
		}

		if err := httpLib.Client.Patch(url, body, nil); err != nil {
			return fmt.Errorf("failed to update resource: %w", err)
		}

		display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Resource updated successfully")
		return nil
	}

	var object map[string]any
	if err := httpLib.Client.Get(url, &object); err != nil {
		return fmt.Errorf("error fetching resource %s: %w", url, err)
	}

	editableBody, err := openapi.FilterEditableFields(openapiSpec, path, "patch", object)
	if err != nil {
		return fmt.Errorf("failed to extract writable properties: %w", err)
	}

	// A list given on the command line replaces the current one, as in the
	// PATCH sent without --editor.
	if err := mergo.Merge(&editableBody, body, mergo.WithOverride); err != nil {
		return fmt.Errorf("failed to merge CLI parameters into the resource: %w", err)
	}

	editableOutput, err := json.MarshalIndent(editableBody, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal writable body: %w", err)
	}

	updatedBody, err := editor.EditValueWithEditor(editableOutput)
	if err != nil {
		return fmt.Errorf("failed to edit properties: %w", err)
	}

	if err := httpLib.Client.Patch(url, json.RawMessage(updatedBody), nil); err != nil {
		return fmt.Errorf("failed to update resource: %w", err)
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Resource updated successfully")

	return nil
}
