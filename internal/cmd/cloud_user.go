// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"github.com/ovh/ovhcloud-cli/internal/assets"
	"github.com/ovh/ovhcloud-cli/internal/completion"
	"github.com/ovh/ovhcloud-cli/internal/services/cloud"
	"github.com/spf13/cobra"
)

func initCloudUserCommand(cloudCmd *cobra.Command) {
	userCmd := &cobra.Command{
		Use:   "user",
		Short: "Manage users in the given cloud project",
	}
	userCmd.PersistentFlags().StringVar(&cloud.CloudProject, "cloud-project", "", "Cloud project ID")

	userListCmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List users",
		Run:     cloud.ListCloudUsers,
	}
	userCmd.AddCommand(withFilterFlag(userListCmd))

	userCmd.AddCommand(&cobra.Command{
		Use:               "get <user_id>",
		Short:             "Get information about a user",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.GetCloudUser,
		Args:              cobra.ExactArgs(1),
	})

	userCreateCmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new user",
		Run:   cloud.CreateCloudUser,
	}
	userCreateCmd.Flags().StringVar(&cloud.UserSpec.Description, "description", "", "Description of the user")
	userCreateCmd.Flags().StringArrayVar(&cloud.UserSpec.Roles, "roles", nil, "Roles assigned to the user")
	addParameterFileFlags(userCreateCmd, false, assets.CloudOpenapiSchema, "/cloud/project/{serviceName}/user", "post", cloud.UserCreateExample, nil)
	addInteractiveEditorFlag(userCreateCmd)
	markFlagsMutuallyExclusive(userCreateCmd, "from-file", "editor")
	userCmd.AddCommand(userCreateCmd)

	userCmd.AddCommand(&cobra.Command{
		Use:               "delete <user_id>",
		Short:             "Delete the given user",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.DeleteCloudUser,
		Args:              cobra.ExactArgs(1),
	})

	// S3 policy commands
	s3PolicyCmd := &cobra.Command{
		Use:   "s3-policy",
		Short: "Manage policies for users on S3™* compatible storage containers (* S3 is a trademark filed by Amazon Technologies,Inc. OVHcloud's service is not sponsored by, endorsed by, or otherwise affiliated with Amazon Technologies,Inc.)",
	}
	userCmd.AddCommand(s3PolicyCmd)

	s3PolicyCmd.AddCommand(&cobra.Command{
		Use:               "get <user_id>",
		Short:             "Get the policy for the given user ID",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.GetUserS3Policy,
		Args:              cobra.ExactArgs(1),
	})

	s3PolicyCreateCmd := &cobra.Command{
		Use:               "create <user_id>",
		Short:             "Create a policy for the given user ID",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.CreateUserS3Policy,
		Args:              cobra.ExactArgs(1),
	}
	s3PolicyCreateCmd.Flags().StringVar(&cloud.StorageS3ContainerPolicySpec.Policy, "policy", "", "Policy in JSON format")
	addParameterFileFlags(s3PolicyCreateCmd, false, assets.CloudOpenapiSchema, "/cloud/project/{serviceName}/user/{userId}/policy", "post", cloud.CloudStorageS3ContainerPolicyExample, nil)
	addInteractiveEditorFlag(s3PolicyCreateCmd)
	markFlagsMutuallyExclusive(s3PolicyCreateCmd, "policy", "from-file", "editor")
	s3PolicyCmd.AddCommand(s3PolicyCreateCmd)

	// Role commands
	roleCmd := &cobra.Command{
		Use:   "role",
		Short: "Manage the roles of users",
	}
	userCmd.AddCommand(roleCmd)

	roleListCmd := &cobra.Command{
		Use:               "list <user_id>",
		Aliases:           []string{"ls"},
		Short:             "List the roles of the given user",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.ListCloudUserRoles,
		Args:              cobra.ExactArgs(1),
	}
	roleCmd.AddCommand(withFilterFlag(roleListCmd))

	roleCmd.AddCommand(&cobra.Command{
		Use:               "add <user_id> <role>",
		Short:             "Add a role, given by name or by ID, to the given user",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.AddCloudUserRole,
		Args:              cobra.ExactArgs(2),
	})

	roleCmd.AddCommand(&cobra.Command{
		Use:   "set <user_id> [<role>...]",
		Short: "Replace the roles of the given user",
		Long: `Replace the roles of the given user with the given ones, by name or by ID.

Given no role, the user is left without any: a user created without a role is
given the "administrator" one.`,
		Example: `  # Give two roles to a user, and only these
  ovhcloud cloud user role set 123456 objectstore_operator compute_operator

  # Remove all the roles of a user
  ovhcloud cloud user role set 123456`,
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.SetCloudUserRoles,
		Args:              cobra.MinimumNArgs(1),
	})

	roleCmd.AddCommand(&cobra.Command{
		Use:               "delete <user_id> <role>",
		Short:             "Delete a role, given by name or by ID, from the given user",
		ValidArgsFunction: completion.CloudResources("/v1/cloud/project/%s/user"),
		Run:               cloud.DeleteCloudUserRole,
		Args:              cobra.ExactArgs(2),
	})

	cloudCmd.AddCommand(userCmd)
}
