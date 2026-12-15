// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cmd_test

import (
	"net/http"

	"github.com/jarcoal/httpmock"
	"github.com/maxatome/go-testdeep/td"
	"github.com/maxatome/tdhttpmock"
	"github.com/ovh/ovhcloud-cli/internal/cmd"
)

const cloudProjectRoles = `{
	"roles": [
		{"id": "role-admin-id", "name": "administrator", "description": "Administrator", "permissions": []},
		{"id": "role-objectstore-id", "name": "objectstore_operator", "description": "ObjectStore Operator", "permissions": []}
	],
	"services": []
}`

func registerCloudProjectRoles() {
	httpmock.RegisterResponder(http.MethodGet,
		"https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/role",
		httpmock.NewStringResponder(200, cloudProjectRoles))
}

func (ms *MockSuite) TestCloudUserRoleListCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet,
		"https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/user/123456/role",
		httpmock.NewStringResponder(200, `[
			{"id": "role-admin-id", "name": "administrator", "description": "Administrator", "permissions": []}
		]`))

	out, err := cmd.Execute("cloud", "user", "role", "list", "123456", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("role-admin-id"))
	assert.Cmp(out, td.Contains("administrator"))
}

func (ms *MockSuite) TestCloudUserRoleAddCmd(assert, require *td.T) {
	registerCloudProjectRoles()
	httpmock.RegisterMatcherResponder(http.MethodPost,
		"https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/user/123456/role",
		tdhttpmock.JSONBody(td.JSON(`{"roleId": "role-objectstore-id"}`)),
		httpmock.NewStringResponder(200, `{"id": 123456, "roles": [{"id": "role-objectstore-id", "name": "objectstore_operator"}]}`),
	)

	out, err := cmd.Execute("cloud", "user", "role", "add", "123456", "objectstore_operator", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("✅ Role 'objectstore_operator' added to user '123456' successfully"))
}

func (ms *MockSuite) TestCloudUserRoleSetCmd(assert, require *td.T) {
	registerCloudProjectRoles()
	httpmock.RegisterMatcherResponder(http.MethodPut,
		"https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/user/123456/role",
		tdhttpmock.JSONBody(td.JSON(`{"rolesIds": ["role-objectstore-id", "role-admin-id"]}`)),
		httpmock.NewStringResponder(200, `{"id": 123456}`),
	)

	// Roles are given by name or by ID
	out, err := cmd.Execute("cloud", "user", "role", "set", "123456", "objectstore_operator", "role-admin-id", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("✅ Roles of user '123456' set successfully"))
}

func (ms *MockSuite) TestCloudUserRoleSetNoneCmd(assert, require *td.T) {
	registerCloudProjectRoles()
	// An empty list is sent, not null
	httpmock.RegisterMatcherResponder(http.MethodPut,
		"https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/user/123456/role",
		tdhttpmock.JSONBody(td.JSON(`{"rolesIds": []}`)),
		httpmock.NewStringResponder(200, `{"id": 123456, "roles": []}`),
	)

	out, err := cmd.Execute("cloud", "user", "role", "set", "123456", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("✅ Roles of user '123456' set successfully"))
}

func (ms *MockSuite) TestCloudUserRoleSetUnknownCmd(assert, require *td.T) {
	registerCloudProjectRoles()

	out, err := cmd.Execute("cloud", "user", "role", "set", "123456", "nope", "--cloud-project", "fakeProjectID")

	require.CmpError(err)
	assert.Cmp(out+err.Error(), td.Contains(`unknown role "nope"`))
	assert.Cmp(httpmock.GetCallCountInfo()["PUT https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/user/123456/role"], 0)
}

func (ms *MockSuite) TestCloudUserRoleDeleteCmd(assert, require *td.T) {
	registerCloudProjectRoles()
	httpmock.RegisterResponder(http.MethodDelete,
		"https://eu.api.ovh.com/v1/cloud/project/fakeProjectID/user/123456/role/role-admin-id",
		httpmock.NewStringResponder(200, ``))

	out, err := cmd.Execute("cloud", "user", "role", "delete", "123456", "administrator", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("✅ Role 'administrator' deleted from user '123456' successfully"))
}
