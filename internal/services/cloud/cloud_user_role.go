// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cloud

import (
	"fmt"
	"net/url"

	"github.com/ovh/ovhcloud-cli/internal/display"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	httpLib "github.com/ovh/ovhcloud-cli/internal/http"
	"github.com/ovh/ovhcloud-cli/internal/services/common"
	"github.com/spf13/cobra"
)

var cloudprojectUserRoleColumnsToDisplay = []string{"id", "name", "description"}

func userRoleEndpoint(projectID, userID string) string {
	return fmt.Sprintf("/v1/cloud/project/%s/user/%s/role", projectID, url.PathEscape(userID))
}

// resolveRoleIDs turns roles given by name or by ID into role IDs, using the
// roles of the project.
func resolveRoleIDs(projectID string, roles []string) ([]string, error) {
	var projectRoles struct {
		Roles []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"roles"`
	}
	if err := httpLib.Client.Get(fmt.Sprintf("/v1/cloud/project/%s/role", projectID), &projectRoles); err != nil {
		return nil, fmt.Errorf("failed to fetch roles of the project: %w", err)
	}

	ids := make([]string, 0, len(roles))
	for _, role := range roles {
		found := false
		for _, projectRole := range projectRoles.Roles {
			if role == projectRole.ID || role == projectRole.Name {
				ids = append(ids, projectRole.ID)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown role %q", role)
		}
	}

	return ids, nil
}

func ListCloudUserRoles(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	common.ManageListRequestNoExpand(userRoleEndpoint(projectID, args[0]), cloudprojectUserRoleColumnsToDisplay, flags.GenericFilters)
}

func AddCloudUserRole(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	roleIDs, err := resolveRoleIDs(projectID, args[1:])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	var user map[string]any
	if err := httpLib.Client.Post(userRoleEndpoint(projectID, args[0]), map[string]any{"roleId": roleIDs[0]}, &user); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to add role: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, user, "✅ Role '%s' added to user '%s' successfully", args[1], args[0])
}

// SetCloudUserRoles replaces the roles of a user with the given ones. Given
// no role, the user is left without any.
func SetCloudUserRoles(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	roleIDs, err := resolveRoleIDs(projectID, args[1:])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	var user map[string]any
	if err := httpLib.Client.Put(userRoleEndpoint(projectID, args[0]), map[string]any{"rolesIds": roleIDs}, &user); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to set roles: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, user, "✅ Roles of user '%s' set successfully", args[0])
}

func DeleteCloudUserRole(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	roleIDs, err := resolveRoleIDs(projectID, args[1:])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("%s/%s", userRoleEndpoint(projectID, args[0]), url.PathEscape(roleIDs[0]))
	if err := httpLib.Client.Delete(endpoint, nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to delete role: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Role '%s' deleted from user '%s' successfully", args[1], args[0])
}
