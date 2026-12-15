// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cmd_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jarcoal/httpmock"
	"github.com/maxatome/go-testdeep/td"
	"github.com/maxatome/tdhttpmock"
	"github.com/ovh/ovhcloud-cli/internal/cmd"
)

const okmsSecretURL = "https://eu.api.ovh.com/v2/okms/resource/fakeOkmsID/secret"

func writeOkmsParametersFile(require *td.T, content string) string {
	file := filepath.Join(require.TempDir(), "params.json")
	require.CmpNoError(os.WriteFile(file, []byte(content), 0o600))
	return file
}

func (ms *MockSuite) TestOkmsSecretListCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, okmsSecretURL,
		httpmock.NewStringResponder(200, `[
			{
				"path": "back/env",
				"metadata": {"currentVersion": 3, "updatedAt": "2025-01-02T03:04:05Z"},
				"version": {"id": 3, "state": "ACTIVE"}
			},
			{
				"path": "front/env",
				"metadata": {"currentVersion": 1, "updatedAt": "2025-01-01T00:00:00Z"},
				"version": {"id": 1, "state": "ACTIVE"}
			}
		]`),
	)

	out, err := cmd.Execute("okms", "secret", "list", "fakeOkmsID", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		[
			{
				"path": "back/env",
				"metadata": {"currentVersion": 3, "updatedAt": "2025-01-02T03:04:05Z"},
				"version": {"id": 3, "state": "ACTIVE"}
			},
			{
				"path": "front/env",
				"metadata": {"currentVersion": 1, "updatedAt": "2025-01-01T00:00:00Z"},
				"version": {"id": 1, "state": "ACTIVE"}
			}
		]`),
	)
}

func (ms *MockSuite) TestOkmsSecretGetCmd(assert, require *td.T) {
	// The slash of the path is escaped, the data is not asked for
	httpmock.RegisterResponder(http.MethodGet, okmsSecretURL+"/back%2Fenv",
		httpmock.NewStringResponder(200, `{
			"path": "back/env",
			"metadata": {"currentVersion": 3},
			"version": {"id": 3, "state": "ACTIVE"}
		}`),
	)

	out, err := cmd.Execute("okms", "secret", "get", "fakeOkmsID", "back/env", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		{
			"path": "back/env",
			"metadata": {"currentVersion": 3},
			"version": {"id": 3, "state": "ACTIVE"}
		}`),
	)
}

func (ms *MockSuite) TestOkmsSecretGetCmdWithData(assert, require *td.T) {
	httpmock.RegisterResponderWithQuery(http.MethodGet, okmsSecretURL+"/back%2Fenv",
		map[string]string{"includeData": "true", "version": "2"},
		httpmock.NewStringResponder(200, `{
			"path": "back/env",
			"version": {"id": 2, "state": "ACTIVE", "data": {"foo": "bar"}}
		}`),
	)

	out, err := cmd.Execute("okms", "secret", "get", "fakeOkmsID", "back/env",
		"--include-data", "--version", "2", "-o", "version.data.foo")
	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("bar"))
}

func (ms *MockSuite) TestOkmsSecretCreateCmd(assert, require *td.T) {
	httpmock.RegisterMatcherResponder(http.MethodPost, okmsSecretURL,
		tdhttpmock.JSONBody(td.JSON(`
			{
				"path": "back/env",
				"metadata": {"casRequired": false, "maxVersions": 5},
				"version": {"data": {"foo": "bar"}}
			}`),
		),
		httpmock.NewStringResponder(200, `{"path": "back/env", "metadata": {"currentVersion": 1}}`),
	)

	// The flags override the parameters of the file, false included
	file := writeOkmsParametersFile(require, `{
		"path": "overridden",
		"metadata": {"casRequired": true},
		"version": {"data": {"foo": "bar"}}
	}`)

	out, err := cmd.Execute("okms", "secret", "create", "fakeOkmsID", "--from-file", file,
		"--path", "back/env", "--cas-required=false", "--max-versions", "5", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		{
			"message": "✅ Secret 'back/env' created successfully",
			"details": {"path": "back/env", "metadata": {"currentVersion": 1}}
		}`),
	)
}

func (ms *MockSuite) TestOkmsSecretCreateCmdWithoutData(assert, require *td.T) {
	_, err := cmd.Execute("okms", "secret", "create", "fakeOkmsID", "--path", "back/env")
	require.CmpError(err)
	assert.Cmp(err.Error(), td.Contains(`mandatory field "version.data" is missing in the parameters`))
	assert.Cmp(httpmock.GetTotalCallCount(), 0)
}

func (ms *MockSuite) TestOkmsSecretEditCmdMetadata(assert, require *td.T) {
	httpmock.RegisterMatcherResponderWithQuery(http.MethodPut, okmsSecretURL+"/back%2Fenv",
		map[string]string{"cas": "3"},
		tdhttpmock.JSONBody(td.JSON(`
			{
				"metadata": {
					"customMetadata": {"env": "prod"},
					"deactivateVersionAfter": "24h",
					"maxVersions": 10
				}
			}`),
		),
		httpmock.NewStringResponder(200, `{"path": "back/env", "metadata": {"currentVersion": 3}}`),
	)

	out, err := cmd.Execute("okms", "secret", "edit", "fakeOkmsID", "back/env", "--cas", "3",
		"--custom-metadata", "env=prod", "--deactivate-version-after", "24h", "--max-versions", "10", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		{
			"message": "✅ Secret 'back/env' updated successfully",
			"details": {"path": "back/env", "metadata": {"currentVersion": 3}}
		}`),
	)
}

func (ms *MockSuite) TestOkmsSecretEditCmdNewVersion(assert, require *td.T) {
	// Only the given parameters are sent: the secret is not fetched
	httpmock.RegisterMatcherResponder(http.MethodPut, okmsSecretURL+"/back%2Fenv",
		tdhttpmock.JSONBody(td.JSON(`{"version": {"data": {"foo": "baz"}}}`)),
		httpmock.NewStringResponder(200, `{"path": "back/env", "metadata": {"currentVersion": 4}}`),
	)

	file := writeOkmsParametersFile(require, `{"version": {"data": {"foo": "baz"}}}`)

	out, err := cmd.Execute("okms", "secret", "edit", "fakeOkmsID", "back/env", "--from-file", file)
	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("✅ Secret 'back/env' updated successfully"))
	assert.Cmp(httpmock.GetTotalCallCount(), 1)
}

func (ms *MockSuite) TestOkmsSecretEditCmdWithoutParameters(assert, require *td.T) {
	out, err := cmd.Execute("okms", "secret", "edit", "fakeOkmsID", "back/env")
	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("No parameters given, nothing to edit"))
	assert.Cmp(httpmock.GetTotalCallCount(), 0)
}

func (ms *MockSuite) TestOkmsSecretDeleteCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodDelete, okmsSecretURL+"/back%2Fenv",
		httpmock.NewStringResponder(200, ``),
	)

	out, err := cmd.Execute("okms", "secret", "delete", "fakeOkmsID", "back/env")
	require.CmpNoError(err)
	assert.Cmp(out, td.Contains("✅ Secret 'back/env' deleted successfully"))
}

func (ms *MockSuite) TestOkmsSecretDeleteCmdError(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodDelete, okmsSecretURL+"/back%2Fenv",
		httpmock.NewStringResponder(404, `{"message": "secret not found"}`),
	)

	_, err := cmd.Execute("okms", "secret", "delete", "fakeOkmsID", "back/env")
	require.CmpError(err)
	assert.Cmp(err.Error(), td.Contains("failed to delete secret"))
	assert.Cmp(err.Error(), td.Contains("secret not found"))
}

func (ms *MockSuite) TestOkmsSecretVersionListCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, okmsSecretURL+"/back%2Fenv/version",
		httpmock.NewStringResponder(200, `[
			{"id": 1, "state": "DEACTIVATED", "createdAt": "2025-01-01T00:00:00Z", "deactivatedAt": "2025-01-02T00:00:00Z"},
			{"id": 2, "state": "ACTIVE", "createdAt": "2025-01-02T00:00:00Z"}
		]`),
	)

	out, err := cmd.Execute("okms", "secret", "version", "list", "fakeOkmsID", "back/env",
		"--filter", `state=="ACTIVE"`, "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		[
			{"id": 2, "state": "ACTIVE", "createdAt": "2025-01-02T00:00:00Z"}
		]`),
	)
}

func (ms *MockSuite) TestOkmsSecretVersionGetCmd(assert, require *td.T) {
	httpmock.RegisterResponderWithQuery(http.MethodGet, okmsSecretURL+"/back%2Fenv/version/2",
		map[string]string{"includeData": "true"},
		httpmock.NewStringResponder(200, `{"id": 2, "state": "ACTIVE", "data": {"foo": "bar"}}`),
	)

	out, err := cmd.Execute("okms", "secret", "version", "get", "fakeOkmsID", "back/env", "2",
		"--include-data", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`{"id": 2, "state": "ACTIVE", "data": {"foo": "bar"}}`))
}

func (ms *MockSuite) TestOkmsSecretVersionCreateCmd(assert, require *td.T) {
	httpmock.RegisterMatcherResponderWithQuery(http.MethodPost, okmsSecretURL+"/back%2Fenv/version",
		map[string]string{"cas": "2"},
		tdhttpmock.JSONBody(td.JSON(`{"data": {"foo": "baz"}}`)),
		httpmock.NewStringResponder(200, `{"id": 3, "state": "ACTIVE"}`),
	)

	file := writeOkmsParametersFile(require, `{"data": {"foo": "baz"}}`)

	out, err := cmd.Execute("okms", "secret", "version", "create", "fakeOkmsID", "back/env",
		"--from-file", file, "--cas", "2", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		{
			"message": "✅ Version 3 of secret 'back/env' created successfully",
			"details": {"id": 3, "state": "ACTIVE"}
		}`),
	)
}

func (ms *MockSuite) TestOkmsSecretVersionEditCmd(assert, require *td.T) {
	httpmock.RegisterMatcherResponder(http.MethodPut, okmsSecretURL+"/back%2Fenv/version/2",
		tdhttpmock.JSONBody(td.JSON(`{"state": "DEACTIVATED"}`)),
		httpmock.NewStringResponder(200, `{"id": 2, "state": "DEACTIVATED"}`),
	)

	out, err := cmd.Execute("okms", "secret", "version", "edit", "fakeOkmsID", "back/env", "2",
		"--state", "DEACTIVATED", "-o", "json")
	require.CmpNoError(err)
	assert.Cmp(json.RawMessage(out), td.JSON(`
		{
			"message": "✅ Version 2 of secret 'back/env' updated successfully",
			"details": {"id": 2, "state": "DEACTIVATED"}
		}`),
	)
}
