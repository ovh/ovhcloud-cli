// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"github.com/ovh/ovhcloud-cli/internal/assets"
	"github.com/ovh/ovhcloud-cli/internal/completion"
	"github.com/ovh/ovhcloud-cli/internal/services/okms"
	"github.com/spf13/cobra"
)

func init() {
	okmsCmd := &cobra.Command{
		Use:   "okms",
		Short: "Retrieve information and manage your OKMS (Key Management Services)",
	}

	// Command to list Okms services
	okmsListCmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List your Okms services",
		Run:     okms.ListOkms,
	}
	okmsCmd.AddCommand(withFilterFlag(okmsListCmd))

	// Command to get a single Okms
	okmsCmd.AddCommand(&cobra.Command{
		Use:               "get <service_name>",
		Short:             "Retrieve information of a specific OKMS",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.GetOkms,
	})

	initOkmsSecretCommand(okmsCmd)

	rootCmd.AddCommand(okmsCmd)
}

func initOkmsSecretCommand(okmsCmd *cobra.Command) {
	secretCmd := &cobra.Command{
		Use:   "secret",
		Short: "Manage the secrets of the given OKMS",
	}
	okmsCmd.AddCommand(secretCmd)

	secretCmd.AddCommand(withFilterFlag(&cobra.Command{
		Use:               "list <okms_id>",
		Aliases:           []string{"ls"},
		Short:             "List the secrets of the given OKMS",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.ListSecrets,
	}))

	secretGetCmd := &cobra.Command{
		Use:               "get <okms_id> <secret_path>",
		Short:             "Get the given secret",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.GetSecret,
	}
	secretGetCmd.Flags().BoolVar(&okms.SecretIncludeData, "include-data", false, "Include the data of the secret version")
	secretGetCmd.Flags().IntVar(&okms.SecretVersion, "version", 0, "Version of the secret to get (default: current version)")
	secretCmd.AddCommand(secretGetCmd)

	secretCreateCmd := &cobra.Command{
		Use:   "create <okms_id>",
		Short: "Create a secret in the given OKMS",
		Long: `Use this command to create a secret in the given OKMS.
The data of the secret is never given on the command line. There are two ways to define the creation parameters:

1. Using a configuration file:

  First you can generate an example of parameters file using the following command:

	ovhcloud okms secret create <okms_id> --init-file ./params.json

  You will be able to choose from several examples of parameters. Once an example has been selected, the content is written in the given file.
  After editing the file to set the correct creation parameters, run:

	ovhcloud okms secret create <okms_id> --from-file ./params.json

  Note that you can also pipe the content of the parameters file, like the following:

	cat ./params.json | ovhcloud okms secret create <okms_id>

  The flags override the parameters of the file:

	ovhcloud okms secret create <okms_id> --from-file ./params.json --path my/secret

2. Using your default text editor:

	ovhcloud okms secret create <okms_id> --editor

  You will be able to choose from several examples of parameters. Once an example has been selected, the CLI will open your
  default text editor to update the parameters. When saving the file, the creation will start.`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.CreateSecret,
	}
	secretCreateCmd.Flags().StringVar(&okms.SecretSpec.Path, "path", "", "Path of the secret")
	addOkmsSecretMetadataFlags(secretCreateCmd)
	addParameterFileFlags(secretCreateCmd, false, assets.OkmsV2OpenapiSchema, okms.SecretSchemaPath, "post", "", nil)
	addInteractiveEditorFlag(secretCreateCmd)
	markFlagsMutuallyExclusive(secretCreateCmd, "from-file", "editor")
	secretCmd.AddCommand(secretCreateCmd)

	secretEditCmd := &cobra.Command{
		Use:   "edit <okms_id> <secret_path>",
		Short: "Edit the metadata of the given secret, or create a new version of it",
		Long: `Use this command to edit the metadata of the given secret, to create a new version of it, or both.
Only the given parameters are updated.

The metadata can be given with flags:

	ovhcloud okms secret edit <okms_id> <secret_path> --max-versions 10

The data of a new version is given in a file, never on the command line:

	ovhcloud okms secret edit <okms_id> <secret_path> --from-file ./params.json

with a content such as:

	{"version": {"data": {"username": "admin", "password": "changeme"}}}`,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.EditSecret,
	}
	secretEditCmd.Flags().IntVar(&okms.SecretCas, "cas", 0, "Version the secret is expected to be at (check-and-set), the update is refused otherwise")
	addOkmsSecretMetadataFlags(secretEditCmd)
	addParameterFileFlags(secretEditCmd, true, nil, "", "", "", nil)
	addInteractiveEditorFlag(secretEditCmd)
	markFlagsMutuallyExclusive(secretEditCmd, "from-file", "editor")
	secretCmd.AddCommand(secretEditCmd)

	secretCmd.AddCommand(&cobra.Command{
		Use:               "delete <okms_id> <secret_path>",
		Short:             "Delete the given secret and all its versions",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.DeleteSecret,
	})

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Manage the versions of the given secret",
	}
	secretCmd.AddCommand(versionCmd)

	versionCmd.AddCommand(withFilterFlag(&cobra.Command{
		Use:               "list <okms_id> <secret_path>",
		Aliases:           []string{"ls"},
		Short:             "List the versions of the given secret",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.ListSecretVersions,
	}))

	versionGetCmd := &cobra.Command{
		Use:               "get <okms_id> <secret_path> <version>",
		Short:             "Get the given version of a secret",
		Args:              cobra.ExactArgs(3),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.GetSecretVersion,
	}
	versionGetCmd.Flags().BoolVar(&okms.SecretIncludeData, "include-data", false, "Include the data of the secret version")
	versionCmd.AddCommand(versionGetCmd)

	versionCreateCmd := &cobra.Command{
		Use:   "create <okms_id> <secret_path>",
		Short: "Create a new version of the given secret",
		Long: `Use this command to create a new version of the given secret.
The data of the version is never given on the command line. There are two ways to define it:

1. Using a configuration file:

	ovhcloud okms secret version create <okms_id> <secret_path> --init-file ./params.json
	ovhcloud okms secret version create <okms_id> <secret_path> --from-file ./params.json

  Note that you can also pipe the content of the parameters file, like the following:

	cat ./params.json | ovhcloud okms secret version create <okms_id> <secret_path>

2. Using your default text editor:

	ovhcloud okms secret version create <okms_id> <secret_path> --editor`,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.CreateSecretVersion,
	}
	versionCreateCmd.Flags().IntVar(&okms.SecretCas, "cas", 0, "Version the secret is expected to be at (check-and-set), the creation is refused otherwise")
	addParameterFileFlags(versionCreateCmd, false, assets.OkmsV2OpenapiSchema, okms.SecretVersionSchemaPath, "post", "", nil)
	addInteractiveEditorFlag(versionCreateCmd)
	markFlagsMutuallyExclusive(versionCreateCmd, "from-file", "editor")
	versionCmd.AddCommand(versionCreateCmd)

	versionEditCmd := &cobra.Command{
		Use:               "edit <okms_id> <secret_path> <version>",
		Short:             "Edit the state of the given version of a secret",
		Args:              cobra.ExactArgs(3),
		ValidArgsFunction: completion.ServiceList("/v2/okms/resource"),
		Run:               okms.EditSecretVersion,
	}
	versionEditCmd.Flags().StringVar(&okms.SecretVersionState, "state", "", "State of the version (ACTIVE, DEACTIVATED, DELETED)")
	versionEditCmd.MarkFlagRequired("state")
	versionCmd.AddCommand(versionEditCmd)
}

func addOkmsSecretMetadataFlags(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&okms.SecretSpec.Metadata.CasRequired, "cas-required", false, "Require the version the secret is expected to be at (check-and-set) on each update")
	cmd.Flags().StringToStringVar(&okms.SecretSpec.Metadata.CustomMetadata, "custom-metadata", nil, "Custom metadata key-value pairs (e.g. --custom-metadata env=prod,team=ops)")
	cmd.Flags().StringVar(&okms.SecretSpec.Metadata.DeactivateVersionAfter, "deactivate-version-after", "", "Duration after which a version is deactivated (e.g. 10h30m10s), 0s to apply the OKMS configuration")
	cmd.Flags().IntVar(&okms.SecretSpec.Metadata.MaxVersions, "max-versions", 0, "Number of versions to keep, 0 to apply the OKMS configuration")
}
