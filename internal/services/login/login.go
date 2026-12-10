// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package login

import (
	"fmt"
	"os"
	"strings"

	"github.com/ovh/ovhcloud-cli/internal/config"
	"github.com/ovh/ovhcloud-cli/internal/display"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	serviceconfig "github.com/ovh/ovhcloud-cli/internal/services/config"
	"github.com/spf13/cobra"
)

// LoginProfileFlag is set by the --profile flag on the login command.
var LoginProfileFlag string

func Login(_ *cobra.Command, _ []string) {
	if LoginOAuth2Flag {
		loginOAuth2()
		return
	}

	selectedRegion := display.RunLoginPicker("Which OVHcloud API do you want to login to ?", []string{"EU", "CA", "US", "Custom endpoint"})

	if selectedRegion == "" {
		return
	}
	customEndpoint := selectedRegion == "Custom endpoint"

	credentials := display.RunLoginInput(customEndpoint)
	rawHeaders := credentials["headers"]
	delete(credentials, "headers")

	for k, v := range credentials {
		if v == "" {
			display.OutputWarning(&flags.OutputFormatConfig, "no value provided for %q", k)
			return
		}
	}

	for name, value := range parseHeadersInput(rawHeaders) {
		credentials[config.HeaderKeyPrefix+name] = value
	}

	// If no configuration file could be loaded, choose the location to write a new one
	if flags.CliConfigPath == "" {
		if !selectConfigPath() {
			return
		}

		defer restrictConfigFilePermissions()
	}

	// Determine the endpoint value
	endpoint := fmt.Sprintf("ovh-%s", strings.ToLower(selectedRegion))
	if customEndpoint {
		endpoint = credentials["endpoint"]
		delete(credentials, "endpoint")
	}

	// If a profile name is provided, store credentials in the profile section
	if LoginProfileFlag != "" {
		if config.IsDefaultProfile(LoginProfileFlag) {
			display.OutputError(&flags.OutputFormatConfig, "%q is a reserved profile name, please choose a different name", config.DefaultProfileName)
			return
		}

		// Store endpoint in the profile section
		if err := config.SetProfileConfigValue(flags.CliConfig, flags.CliConfigPath, LoginProfileFlag, "endpoint", endpoint); err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to write profile endpoint: %s", err)
			return
		}

		// Store credentials in the profile section
		for k, v := range credentials {
			if err := config.SetProfileConfigValue(flags.CliConfig, flags.CliConfigPath, LoginProfileFlag, k, v); err != nil {
				display.OutputError(&flags.OutputFormatConfig, "failed to write profile configuration %q: %s", k, err)
				return
			}
		}

		// If no active profile is set yet, set this one as active
		if !config.IsProfileMode(flags.CliConfig, "") {
			if err := config.SetActiveProfile(flags.CliConfig, flags.CliConfigPath, LoginProfileFlag); err != nil {
				display.OutputError(&flags.OutputFormatConfig, "failed to set active profile: %s", err)
				return
			}
		}

		display.OutputInfo(&flags.OutputFormatConfig, nil, "Credentials saved to profile %q", LoginProfileFlag)
		return
	}

	// Legacy mode: store credentials in endpoint section
	configSection := endpoint
	serviceconfig.SetEndpoint(nil, []string{legacyEndpointArg(selectedRegion, endpoint, customEndpoint)})

	for k, v := range credentials {
		if err := config.SetConfigValue(flags.CliConfig, flags.CliConfigPath, configSection, k, v); err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to write configuration %q: %s", k, err)
			return
		}
	}
}

// selectConfigPath asks the user where to store the configuration when no
// configuration file could be loaded. It returns false if no location is chosen.
func selectConfigPath() bool {
	if flags.CliConfigPath != "" {
		return true
	}

	choices := make(map[string]string, len(config.ConfigPaths))
	expandedPaths := config.ExpandConfigPaths()
	for idx, cfg := range config.ConfigPaths {
		choices[cfg] = expandedPaths[idx]
	}

	_, path, err := display.RunGenericChoicePicker("Please choose a location to store your configuration", choices, 0)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to select a config path: %s", err)
		return false
	}

	if path == "" {
		display.OutputWarning(&flags.OutputFormatConfig, "no config path selected, configuration not saved")
		return false
	}

	flags.CliConfigPath = path

	return true
}

// restrictConfigFilePermissions makes a configuration file created by the
// login readable by its owner only.
func restrictConfigFilePermissions() {
	if err := os.Chmod(flags.CliConfigPath, 0600); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to set permissions on config file: %s", err)
	}
}

// legacyEndpointArg returns the value to pass to serviceconfig.SetEndpoint
// when saving credentials in legacy (non-profile) mode: the raw URL for a
// custom endpoint, or the uppercased region name (EU/CA/US) otherwise.
func legacyEndpointArg(selectedRegion, endpoint string, customEndpoint bool) string {
	if customEndpoint {
		return endpoint
	}
	return strings.ToUpper(selectedRegion)
}

// parseHeadersInput parses a raw "Name: value, Name2: value2" string (as
// typed in the custom-endpoint login prompt) into a map of header name to
// value. Blank input, or pairs missing a "name: value"/"name=value"
// separator, are skipped.
func parseHeadersInput(raw string) map[string]string {
	headers := map[string]string{}

	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}

		name, value, ok := strings.Cut(pair, ":")
		if !ok {
			name, value, ok = strings.Cut(pair, "=")
		}
		if !ok {
			continue
		}

		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		headers[name] = strings.TrimSpace(value)
	}

	return headers
}
