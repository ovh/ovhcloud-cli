// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package completion

import (
	"slices"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/ovh/go-ovh/ovh"
	httpLib "github.com/ovh/ovhcloud-cli/internal/http"
	"github.com/spf13/cobra"
)

func TestCloudResourceChain(t *testing.T) {
	httpmock.Activate(t)

	client, err := ovh.NewClient("ovh-eu", "app_key", "app_secret", "consumer_key")
	if err != nil {
		t.Fatal(err)
	}
	httpLib.Client = httpLib.NewAPIClient(client)
	t.Cleanup(func() { httpLib.Client = nil })

	const base = "https://eu.api.ovh.com/v2/publicCloud/project/fakeProjectID/managedKubernetes"
	httpmock.RegisterResponder("GET", "https://eu.api.ovh.com/1.0/auth/time",
		httpmock.NewStringResponder(200, "0"))
	httpmock.RegisterResponder("GET", base,
		httpmock.NewStringResponder(200, `[{"id": "cluster-1"}]`))
	httpmock.RegisterResponder("GET", base+"/cluster-1/nodepool",
		httpmock.NewStringResponder(200, `[{"id": "np-1"}]`))
	httpmock.RegisterResponder("GET", base+"/cluster-1/nodepool/np-1/node",
		httpmock.NewStringResponder(200, `[{"id": "node-1"}]`))

	complete := CloudResourceChain(
		"/v2/publicCloud/project/%s/managedKubernetes",
		"/v2/publicCloud/project/%s/managedKubernetes/%s/nodepool",
		"/v2/publicCloud/project/%s/managedKubernetes/%s/nodepool/%s/node",
	)

	cmd := &cobra.Command{}
	cmd.Flags().String("cloud-project", "", "")
	if err := cmd.Flags().Set("cloud-project", "fakeProjectID"); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		args []string
		want []string
	}{
		{args: nil, want: []string{"cluster-1"}},
		{args: []string{"cluster-1"}, want: []string{"np-1"}},
		{args: []string{"cluster-1", "np-1"}, want: []string{"node-1"}},
		// Every argument already given: nothing left to complete, no API call.
		{args: []string{"cluster-1", "np-1", "node-1"}, want: nil},
	}

	for _, tt := range tests {
		callsBefore := httpmock.GetTotalCallCount()
		got, directive := complete(cmd, tt.args, "")
		if !slices.Equal(got, tt.want) {
			t.Errorf("args %q: got %q, want %q", tt.args, got, tt.want)
		}
		if directive != cobra.ShellCompDirectiveNoFileComp {
			t.Errorf("args %q: got directive %v, want %v", tt.args, directive, cobra.ShellCompDirectiveNoFileComp)
		}
		if tt.want == nil && httpmock.GetTotalCallCount() != callsBefore {
			t.Errorf("args %q: expected no API call", tt.args)
		}
	}
}
