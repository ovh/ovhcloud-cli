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

const managedKubernetesNodepoolV2Endpoint = managedKubernetesV2Endpoint + "/kube-12345/nodepool"

// managedKubernetesNodepoolV2Object is a node pool as returned by the API v2.
const managedKubernetesNodepoolV2Object = `{
	"id": "np-12345",
	"checksum": "abc123",
	"resourceStatus": "READY",
	"createdAt": "2025-12-04T15:29:32Z",
	"updatedAt": "2025-12-05T15:51:08Z",
	"currentState": {
		"name": "nodepool1",
		"availabilityZone": "eu-west-par-a",
		"billingType": "HOURLY",
		"desiredNodes": 3,
		"nodeConfig": {"flavor": "b3-8", "attachFloatingIp": {"enabled": false}},
		"antiAffinity": {"enabled": false},
		"autoscaler": {"enabled": true, "minNodes": 1, "maxNodes": 5, "scaleDown": {"utilizationThreshold": 0.5}},
		"status": {"currentNodes": 3, "readyNodes": 2, "upToDateNodes": 3},
		"template": {
			"metadata": {"labels": {"env": "prod"}},
			"spec": {"taints": [{"key": "k", "value": "v", "effect": "NoSchedule"}], "unschedulable": false}
		}
	},
	"targetSpec": {
		"name": "nodepool1",
		"availabilityZone": "eu-west-par-a",
		"billingType": "HOURLY",
		"desiredNodes": 3,
		"nodeConfig": {"flavor": "b3-8"},
		"autoscaler": {"enabled": true, "minNodes": 1, "maxNodes": 5},
		"template": {"metadata": {"labels": {"env": "prod"}}}
	}
}`

func (ms *MockSuite) TestManagedKubernetesNodepoolListCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint,
		httpmock.NewStringResponder(200, `[`+managedKubernetesNodepoolV2Object+`]`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "list", "kube-12345", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.String(out, `
┌──────────┬───────────┬────────┬───────────────┬───────────────┬──────────────────┬────────┬──────────────────────┐
│    ID    │   name    │ flavor │ desired nodes │ current nodes │ up-to-date nodes │ status │      created at      │
├──────────┼───────────┼────────┼───────────────┼───────────────┼──────────────────┼────────┼──────────────────────┤
│ np-12345 │ nodepool1 │ b3-8   │ 3             │ 3             │ 3                │ READY  │ 2025-12-04T15:29:32Z │
└──────────┴───────────┴────────┴───────────────┴───────────────┴──────────────────┴────────┴──────────────────────┘
💡 Use option -o json or -o yaml to get the raw output with all information`[1:])
}

func (ms *MockSuite) TestManagedKubernetesNodepoolGetCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, managedKubernetesNodepoolV2Object).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "get", "kube-12345", "np-12345", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(cleanWhitespacesHelper(out), td.All(
		td.Contains("nodepool1"),
		td.Contains("**Flavor**:            b3-8"),
		td.Contains("**Availability zone**: eu-west-par-a"),
		td.Contains("**Ready nodes**:      2"),
		td.Contains("**Max nodes**: 5"),
		td.Contains("env: prod"),
		td.Contains("k=v:NoSchedule"),
	))
}

// TestManagedKubernetesNodepoolGetCmdPartialState tests that absent values are shown as "-",
// while 0 values are kept.
func (ms *MockSuite) TestManagedKubernetesNodepoolGetCmdPartialState(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{
			"id": "np-12345",
			"resourceStatus": "CREATING",
			"currentState": {
				"desiredNodes": 0,
				"autoscaler": {"enabled": true, "minNodes": 0, "maxNodes": 5, "scaleDown": {"utilizationThreshold": 0}}
			},
			"targetSpec": {"name": "nodepool1"}
		}`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "get", "kube-12345", "np-12345", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(cleanWhitespacesHelper(out), td.All(
		td.Contains("nodepool1"),
		td.Contains("**Billing type**:      -"),
		td.Contains("**Desired nodes**:    0"),
		td.Contains("**Min nodes**: 0"),
		td.Contains("**Scale down unneeded time (s)**: -"),
		td.Contains("**Scale down utilization threshold**: 0"),
		td.Not(td.Contains("no value")),
	))
}

// TestManagedKubernetesNodepoolGetCmdTaintWithoutValue tests that a taint without a value is shown
// in kubectl syntax (key:effect), and that an empty label list is shown as [].
func (ms *MockSuite) TestManagedKubernetesNodepoolGetCmdTaintWithoutValue(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{
			"id": "np-12345",
			"resourceStatus": "READY",
			"currentState": {
				"name": "nodepool1",
				"template": {
					"metadata": {"labels": {}},
					"spec": {"taints": [{"key": "dedicated", "effect": "NoSchedule"}]}
				}
			},
			"targetSpec": {"name": "nodepool1"}
		}`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "get", "kube-12345", "np-12345", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.Cmp(cleanWhitespacesHelper(out), td.All(
		td.Contains("**Labels**: []"),
		td.Contains("- dedicated:NoSchedule"),
		td.Not(td.Contains("dedicated=")),
		td.Contains("**Unschedulable**: -"),
		td.Not(td.Contains("no value")),
	))
}

func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmd(assert, require *td.T) {
	httpmock.RegisterMatcherResponder(http.MethodPost, managedKubernetesNodepoolV2Endpoint,
		tdhttpmock.JSONBody(td.JSON(`{
			"targetSpec": {
				"name": "mynodepool",
				"desiredNodes": 3,
				"availabilityZone": "eu-west-par-a",
				"billingType": "MONTHLY",
				"nodeConfig": {"flavor": "b3-8", "attachFloatingIp": {"enabled": true}},
				"antiAffinity": {"enabled": true},
				"autoscaler": {"enabled": true, "minNodes": 0, "maxNodes": 5, "scaleDown": {"utilizationThreshold": 0.4, "unneededTimeSeconds": 0}},
				"template": {
					"spec": {"taints": [{"key": "k", "value": "v", "effect": "NoSchedule"}], "unschedulable": false}
				}
			}
		}`)),
		httpmock.NewStringResponder(200, `{"id": "np-12345"}`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID",
		"--name", "mynodepool",
		"--flavor", "b3-8",
		"--desired-nodes", "3",
		"--availability-zone", "eu-west-par-a",
		"--billing-type", "MONTHLY",
		"--attach-floating-ip",
		"--anti-affinity-enabled",
		"--autoscaler-enabled",
		"--autoscaler-min-nodes", "0",
		"--autoscaler-max-nodes", "5",
		"--autoscaler-scale-down-utilization-threshold", "0.4",
		"--autoscaler-scale-down-unneeded-time-seconds", "0",
		"--template-taints", "k=v:NoSchedule",
		"--template-unschedulable=false")

	require.CmpNoError(err)
	assert.String(out, `✅ Node pool created successfully (id: np-12345)`)
}

func (ms *MockSuite) TestManagedKubernetesNodepoolCreateWaitCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodPost, managedKubernetesNodepoolV2Endpoint,
		httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": [{"id": "task-1", "status": "PENDING"}]}`).Once())
	// A task in ERROR fails the wait with the task errors
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1",
		httpmock.NewStringResponder(200, `{"id": "task-1", "type": "NODEPOOL_CREATE", "status": "ERROR", "errors": [{"message": "quota exceeded"}]}`))

	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID",
		"--flavor", "b3-8",
		"--wait")

	require.CmpError(err)
	assert.Contains(err.Error(), "task task-1 failed: NODEPOOL_CREATE: quota exceeded")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolEditWaitCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "checksum": "abc123", "targetSpec": {"desiredNodes": 3}}`).Once())
	// The task to wait for comes from the PUT answer
	httpmock.RegisterResponder(http.MethodPut, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": [{"id": "task-1", "status": "PENDING"}]}`).Once())
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1",
		httpmock.NewStringResponder(200, `{"id": "task-1", "status": "DONE"}`))

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "edit", "kube-12345", "np-12345",
		"--cloud-project", "fakeProjectID",
		"--desired-nodes", "4",
		"--wait")

	require.CmpNoError(err)
	// Only the message of the end of the wait: two messages would break -o json
	assert.String(out, "✅ Node pool np-12345 update done")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolEditWaitErrorTaskCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "checksum": "abc123", "targetSpec": {"desiredNodes": 3}}`).Once())
	// The update task the PUT started is already in ERROR: it is waited for, not skipped
	httpmock.RegisterResponder(http.MethodPut, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": [{"id": "task-1", "status": "ERROR"}]}`).Once())
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1",
		httpmock.NewStringResponder(200, `{"id": "task-1", "type": "NODEPOOL_UPDATE", "status": "ERROR", "errors": [{"message": "invalid flavor"}]}`))

	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "edit", "kube-12345", "np-12345",
		"--cloud-project", "fakeProjectID",
		"--desired-nodes", "4",
		"--wait")

	require.CmpError(err)
	assert.Contains(err.Error(), "task task-1 failed: NODEPOOL_UPDATE: invalid flavor")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolEditWaitOnlyCmd(assert, require *td.T) {
	// The project comes from the environment: --cloud-project would count as a parameter
	assert.Setenv("OVH_CLOUD_PROJECT_SERVICE", "fakeProjectID")

	// --wait alone gives nothing to edit: no request is sent
	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "edit", "kube-12345", "np-12345",
		"--wait")

	require.CmpNoError(err)
	assert.String(out, "🟠 No parameters given, nothing to edit")
}

// TestManagedKubernetesNodepoolCreateCmdEmpty tests that zero desired nodes is sent rather than omitted.
func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmdEmpty(assert, require *td.T) {
	httpmock.RegisterMatcherResponder(http.MethodPost, managedKubernetesNodepoolV2Endpoint,
		tdhttpmock.JSONBody(td.JSON(`{"targetSpec": {"desiredNodes": 0, "nodeConfig": {"flavor": "b3-8"}}}`)),
		httpmock.NewStringResponder(200, `{"id": "np-12345"}`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID", "--flavor", "b3-8", "--desired-nodes", "0")

	require.CmpNoError(err)
	assert.Contains(out, "created successfully")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmdMissingClusterID(assert, require *td.T) {
	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "--cloud-project", "fakeProjectID")

	require.CmpError(err)
}

func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmdMissingFlavor(assert, require *td.T) {
	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID", "--desired-nodes", "3")
	require.CmpError(err)
	assert.Contains(err.Error(), `required flag(s) "flavor" not set`)
}

func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmdWithoutDesiredNodes(assert, require *td.T) {
	httpmock.RegisterMatcherResponder(http.MethodPost, managedKubernetesNodepoolV2Endpoint,
		tdhttpmock.JSONBody(td.JSON(`{"targetSpec": {"nodeConfig": {"flavor": "b3-8"}}}`)),
		httpmock.NewStringResponder(200, managedKubernetesNodepoolV2Object))

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID", "--flavor", "b3-8")
	require.CmpNoError(err)
	assert.Contains(out, "created successfully")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmdInvalidTaint(assert, require *td.T) {
	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID", "--flavor", "b3-8", "--desired-nodes", "1", "--template-taints", "novalue")

	require.CmpError(err)
	assert.Contains(err.Error(), "invalid taint format")
}

// TestManagedKubernetesNodepoolCreateCmdTaintWithoutValue tests that a taint value is optional, as with kubectl.
func (ms *MockSuite) TestManagedKubernetesNodepoolCreateCmdTaintWithoutValue(assert, require *td.T) {
	httpmock.RegisterMatcherResponder(http.MethodPost, managedKubernetesNodepoolV2Endpoint,
		tdhttpmock.JSONBody(td.JSON(`{"targetSpec": {"desiredNodes": 1, "nodeConfig": {"flavor": "b3-8"},
			"template": {"spec": {"taints": [{"key": "dedicated", "value": "", "effect": "NoSchedule"}]}}}}`)),
		httpmock.NewStringResponder(200, `{"id": "np-12345"}`).Once())

	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "create", "kube-12345",
		"--cloud-project", "fakeProjectID", "--flavor", "b3-8", "--desired-nodes", "1", "--template-taints", "dedicated:NoSchedule")

	require.CmpNoError(err)
}

// TestManagedKubernetesNodepoolEditCmd tests that editing a node pool preserves its checksum
// (optimistic locking) and only sends the mutable fields.
func (ms *MockSuite) TestManagedKubernetesNodepoolEditCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, managedKubernetesNodepoolV2Object).Once())

	httpmock.RegisterMatcherResponder(http.MethodPut, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		tdhttpmock.JSONBody(td.JSON(`{
			"checksum": "abc123",
			"targetSpec": {
				"desiredNodes": 4,
				"autoscaler": {"enabled": false, "minNodes": 1, "maxNodes": 5},
				"template": {
					"metadata": {"labels": {"env": "prod", "team": "a"}},
					"spec": {"unschedulable": true}
				}
			}
		}`)),
		httpmock.NewStringResponder(200, `{}`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "edit", "kube-12345", "np-12345",
		"--cloud-project", "fakeProjectID",
		"--desired-nodes", "4",
		"--autoscaler-enabled=false",
		"--template-labels", "team=a",
		"--template-unschedulable")

	require.CmpNoError(err)
	assert.Contains(out, "updated successfully")
}

// TestManagedKubernetesNodepoolEditCmdReplacesTaints tests that the given taints replace the
// current ones, so a taint effect can be changed without duplicating its key.
func (ms *MockSuite) TestManagedKubernetesNodepoolEditCmdReplacesTaints(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{
			"id": "np-12345",
			"checksum": "abc123",
			"targetSpec": {
				"desiredNodes": 3,
				"template": {"spec": {"taints": [{"key": "dedicated", "value": "gpu", "effect": "NoSchedule"}]}}
			}
		}`).Once())

	httpmock.RegisterMatcherResponder(http.MethodPut, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		tdhttpmock.JSONBody(td.JSONPointer("/targetSpec/template/spec/taints", []any{
			map[string]any{"key": "dedicated", "value": "gpu", "effect": "NoExecute"},
		})),
		httpmock.NewStringResponder(200, `{}`).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "edit", "kube-12345", "np-12345",
		"--cloud-project", "fakeProjectID",
		"--template-taints", "dedicated=gpu:NoExecute")

	require.CmpNoError(err)
	assert.Contains(out, "updated successfully")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolDeleteCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodDelete, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, ``).Once())

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "delete", "kube-12345", "np-12345", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.String(out, `✅ Node pool deletion requested`)
}

func (ms *MockSuite) TestManagedKubernetesNodepoolDeleteWaitCmd(assert, require *td.T) {
	httpmock.RegisterResponder(http.MethodDelete, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": [{"id": "task-1", "status": "PENDING"}]}`).Once())
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1",
		httpmock.NewStringResponder(200, `{"id": "task-1", "status": "DONE"}`))

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "delete", "kube-12345", "np-12345", "--wait", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.String(out, `✅ Node pool deleted successfully`)
}

func (ms *MockSuite) TestManagedKubernetesNodepoolDeleteWaitSkipsPreviousErrorTaskCmd(assert, require *td.T) {
	// A node pool whose creation failed keeps the failed task in currentTasks: only the deletion task is awaited
	httpmock.RegisterResponder(http.MethodDelete, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "resourceStatus": "DELETING", "currentTasks": [
			{"id": "task-create", "status": "ERROR", "type": "NODEPOOL_CREATE", "errors": [{"message": "Creation of the nodepool failed"}]},
			{"id": "task-delete", "status": "PENDING", "type": "NODEPOOL_DELETE"}
		]}`).Once())
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-delete",
		httpmock.NewStringResponder(200, `{"id": "task-delete", "status": "DONE"}`))

	out, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "delete", "kube-12345", "np-12345", "--wait", "--cloud-project", "fakeProjectID")

	require.CmpNoError(err)
	assert.String(out, `✅ Node pool deleted successfully`)
	assert.Cmp(httpmock.GetCallCountInfo()["GET "+managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-create"], 0)
}

func (ms *MockSuite) TestManagedKubernetesNodepoolDeleteWaitWithoutTaskCmd(assert, require *td.T) {
	// No task in the answer means nothing to wait for: that is an error, not a silent success
	httpmock.RegisterResponder(http.MethodDelete, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": []}`).Once())

	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "delete", "kube-12345", "np-12345", "--wait", "--cloud-project", "fakeProjectID")

	require.CmpError(err)
	assert.Contains(err.Error(), "no task to wait for")
}

func (ms *MockSuite) TestManagedKubernetesNodepoolDeleteWaitInvalidTaskCmd(assert, require *td.T) {
	// A malformed task fails before any task is polled, even after a valid one
	for _, tc := range []struct {
		task string
		want string
	}{
		{task: `"task-2"`, want: "invalid task: task-2"},
		{task: `{"status": "PENDING"}`, want: "task without id"},
	} {
		httpmock.RegisterResponder(http.MethodDelete, managedKubernetesNodepoolV2Endpoint+"/np-12345",
			httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": [{"id": "task-1", "status": "PENDING"}, `+tc.task+`]}`).Once())

		_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "delete", "kube-12345", "np-12345", "--wait", "--cloud-project", "fakeProjectID")

		require.CmpError(err, tc.task)
		assert.Contains(err.Error(), tc.want, tc.task)
		assert.Cmp(httpmock.GetCallCountInfo()["GET "+managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1"], 0, tc.task)
		cmd.PostExecute()
	}
}

func (ms *MockSuite) TestManagedKubernetesNodepoolDeleteWaitUnknownTaskStatusCmd(assert, require *td.T) {
	// An unknown status fails at once instead of polling until the timeout
	httpmock.RegisterResponder(http.MethodDelete, managedKubernetesNodepoolV2Endpoint+"/np-12345",
		httpmock.NewStringResponder(200, `{"id": "np-12345", "currentTasks": [{"id": "task-1", "status": "PENDING"}]}`).Once())
	httpmock.RegisterResponder(http.MethodGet, managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1",
		httpmock.NewStringResponder(200, `{"id": "task-1", "status": "CANCELLED"}`))

	_, err := cmd.Execute("cloud", "managed-kubernetes", "nodepool", "delete", "kube-12345", "np-12345", "--wait", "--cloud-project", "fakeProjectID")

	require.CmpError(err)
	assert.Contains(err.Error(), `task task-1 has an unknown status "CANCELLED"`)
	assert.Cmp(httpmock.GetCallCountInfo()["GET "+managedKubernetesNodepoolV2Endpoint+"/np-12345/task/task-1"], 1)
}
