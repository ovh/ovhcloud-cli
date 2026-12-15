// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package okms

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"

	"github.com/ovh/ovhcloud-cli/internal/assets"
	"github.com/ovh/ovhcloud-cli/internal/display"
	"github.com/ovh/ovhcloud-cli/internal/editor"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	httpLib "github.com/ovh/ovhcloud-cli/internal/http"
	"github.com/ovh/ovhcloud-cli/internal/openapi"
	"github.com/ovh/ovhcloud-cli/internal/services/common"
	"github.com/ovh/ovhcloud-cli/internal/utils"
	"github.com/spf13/cobra"
)

const (
	SecretSchemaPath        = "/okms/resource/{okmsId}/secret"
	SecretVersionSchemaPath = "/okms/resource/{okmsId}/secret/{path}/version"

	secretEditSchemaPath = "/okms/resource/{okmsId}/secret/{path}"
)

var (
	okmsSecretColumnsToDisplay        = []string{"path", "metadata.currentVersion currentVersion", "version.state state", "metadata.updatedAt updatedAt"}
	okmsSecretVersionColumnsToDisplay = []string{"id", "state", "createdAt", "deactivatedAt"}

	//go:embed templates/okms_secret.tmpl
	okmsSecretTemplate string

	//go:embed templates/okms_secret_version.tmpl
	okmsSecretVersionTemplate string

	// SecretSpec holds the secret parameters given on the command line.
	// The data of a secret is never one of them: it would end up in the
	// shell history and in the process list.
	SecretSpec struct {
		Path     string
		Metadata struct {
			CasRequired            bool
			CustomMetadata         map[string]string
			DeactivateVersionAfter string
			MaxVersions            int
		}
	}

	// SecretCas is the version the secret is expected to be at (--cas)
	SecretCas int

	// SecretIncludeData asks for the data of the secret version (--include-data)
	SecretIncludeData bool

	// SecretVersion is the version of the secret to get (--version)
	SecretVersion int

	// SecretVersionState is the state to give to a secret version (--state)
	SecretVersionState string
)

func secretEndpoint(okmsID string) string {
	return fmt.Sprintf("/v2/okms/resource/%s/secret", url.PathEscape(okmsID))
}

// secretPathEndpoint escapes the path of the secret: its slashes are part of
// its name, not of the URL.
func secretPathEndpoint(okmsID, path string) string {
	return fmt.Sprintf("%s/%s", secretEndpoint(okmsID), url.PathEscape(path))
}

func withQuery(endpoint string, query url.Values) string {
	if len(query) == 0 {
		return endpoint
	}
	return endpoint + "?" + query.Encode()
}

func casQuery(cmd *cobra.Command) url.Values {
	query := url.Values{}
	if cmd.Flags().Changed("cas") {
		query.Set("cas", strconv.Itoa(SecretCas))
	}
	return query
}

func dataQuery() url.Values {
	query := url.Values{}
	if SecretIncludeData {
		query.Set("includeData", "true")
	}
	return query
}

// secretParameters returns the parameters given on the command line. Only the
// flags that were set are kept, so that a value such as --cas-required=false
// is sent.
func secretParameters(cmd *cobra.Command) map[string]any {
	parameters := map[string]any{}
	if cmd.Flags().Changed("path") {
		parameters["path"] = SecretSpec.Path
	}

	metadata := map[string]any{}
	if cmd.Flags().Changed("cas-required") {
		metadata["casRequired"] = SecretSpec.Metadata.CasRequired
	}
	if cmd.Flags().Changed("custom-metadata") {
		customMetadata := make(map[string]any, len(SecretSpec.Metadata.CustomMetadata))
		for key, value := range SecretSpec.Metadata.CustomMetadata {
			customMetadata[key] = value
		}
		metadata["customMetadata"] = customMetadata
	}
	if cmd.Flags().Changed("deactivate-version-after") {
		metadata["deactivateVersionAfter"] = SecretSpec.Metadata.DeactivateVersionAfter
	}
	if cmd.Flags().Changed("max-versions") {
		metadata["maxVersions"] = SecretSpec.Metadata.MaxVersions
	}
	if len(metadata) > 0 {
		parameters["metadata"] = metadata
	}

	return parameters
}

func ListSecrets(_ *cobra.Command, args []string) {
	common.ManageListRequestNoExpand(secretEndpoint(args[0]), okmsSecretColumnsToDisplay, flags.GenericFilters)
}

func GetSecret(cmd *cobra.Command, args []string) {
	query := dataQuery()
	if cmd.Flags().Changed("version") {
		query.Set("version", strconv.Itoa(SecretVersion))
	}

	var secret map[string]any
	if err := httpLib.Client.Get(withQuery(secretPathEndpoint(args[0], args[1]), query), &secret); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to fetch secret: %s", err)
		return
	}

	display.OutputObject(secret, args[1], okmsSecretTemplate, &flags.OutputFormatConfig)
}

func CreateSecret(cmd *cobra.Command, args []string) {
	secret, err := common.CreateResource(
		cmd,
		SecretSchemaPath,
		secretEndpoint(args[0]),
		"",
		secretParameters(cmd),
		assets.OkmsV2OpenapiSchema,
		[]string{"path", "version.data"},
	)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to create secret: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, secret, "✅ Secret '%s' created successfully", secret["path"])
}

// EditSecret updates the metadata of a secret, creates a new version of it,
// or both. The update only holds what was given: common.EditResource cannot
// be used here, as it sends the whole resource back, version included, and a
// version in the update is a new version to create.
func EditSecret(cmd *cobra.Command, args []string) {
	endpoint := secretPathEndpoint(args[0], args[1])
	parameters := map[string]any{}

	switch {
	case flags.ParametersViaEditor:
		var secret map[string]any
		if err := httpLib.Client.Get(endpoint, &secret); err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to fetch secret: %s", err)
			return
		}

		editable, err := openapi.FilterEditableFields(assets.OkmsV2OpenapiSchema, secretEditSchemaPath, "put", secret)
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to extract writable properties: %s", err)
			return
		}
		delete(editable, "version")
		parameters = editable
	case flags.ParametersFile != "":
		content, err := os.ReadFile(flags.ParametersFile)
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to read given file: %s", err)
			return
		}
		if err := json.Unmarshal(content, &parameters); err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to parse given file: %s", err)
			return
		}
	}

	if err := utils.MergeMaps(parameters, secretParameters(cmd)); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to merge parameters: %s", err)
		return
	}

	if flags.ParametersViaEditor {
		content, err := json.MarshalIndent(parameters, "", "  ")
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to marshal parameters: %s", err)
			return
		}
		edited, err := editor.EditValueWithEditor(content)
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to edit parameters using editor: %s", err)
			return
		}
		parameters = map[string]any{}
		if err := json.Unmarshal(edited, &parameters); err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to parse given parameters: %s", err)
			return
		}
	}

	if len(parameters) == 0 {
		display.OutputInfo(&flags.OutputFormatConfig, nil, "🟠 No parameters given, nothing to edit")
		return
	}

	var secret map[string]any
	if err := httpLib.Client.Put(withQuery(endpoint, casQuery(cmd)), parameters, &secret); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to update secret: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, secret, "✅ Secret '%s' updated successfully", args[1])
}

func DeleteSecret(_ *cobra.Command, args []string) {
	if err := httpLib.Client.Delete(secretPathEndpoint(args[0], args[1]), nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to delete secret: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Secret '%s' deleted successfully", args[1])
}

func ListSecretVersions(_ *cobra.Command, args []string) {
	common.ManageListRequestNoExpand(secretPathEndpoint(args[0], args[1])+"/version", okmsSecretVersionColumnsToDisplay, flags.GenericFilters)
}

func GetSecretVersion(_ *cobra.Command, args []string) {
	endpoint := fmt.Sprintf("%s/version/%s", secretPathEndpoint(args[0], args[1]), url.PathEscape(args[2]))

	var version map[string]any
	if err := httpLib.Client.Get(withQuery(endpoint, dataQuery()), &version); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to fetch secret version: %s", err)
		return
	}

	display.OutputObject(version, fmt.Sprintf("%s (%s)", args[1], args[2]), okmsSecretVersionTemplate, &flags.OutputFormatConfig)
}

func CreateSecretVersion(cmd *cobra.Command, args []string) {
	version, err := common.CreateResource(
		cmd,
		SecretVersionSchemaPath,
		withQuery(secretPathEndpoint(args[0], args[1])+"/version", casQuery(cmd)),
		"",
		map[string]any{},
		assets.OkmsV2OpenapiSchema,
		[]string{"data"},
	)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to create secret version: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, version, "✅ Version %v of secret '%s' created successfully", version["id"], args[1])
}

func EditSecretVersion(_ *cobra.Command, args []string) {
	endpoint := fmt.Sprintf("%s/version/%s", secretPathEndpoint(args[0], args[1]), url.PathEscape(args[2]))

	var version map[string]any
	if err := httpLib.Client.Put(endpoint, map[string]any{"state": SecretVersionState}, &version); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to update secret version: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, version, "✅ Version %s of secret '%s' updated successfully", args[2], args[1])
}
