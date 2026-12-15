// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"github.com/ovh/ovhcloud-cli/internal/services/login"
	"github.com/spf13/cobra"
)

func init() {
	loginCmd := &cobra.Command{
		Use:     "login",
		Short:   "Login to your OVHcloud account to create API credentials",
		Example: "ovhcloud login\novhcloud login --profile work\novhcloud login --oauth2",
		Run:     login.Login,
	}

	loginCmd.Flags().StringVar(&login.LoginProfileFlag, "profile", "", "Store credentials under the given profile name")
	loginCmd.Flags().BoolVar(&login.LoginOAuth2Flag, "oauth2", false, "Log in through a browser with the OAuth2 authorization code flow, and store the access token")
	loginCmd.Flags().StringVar(&login.LoginOAuth2RedirectURLFlag, "redirect-url", login.DefaultOAuth2RedirectURL, "Callback URL of the OAuth2 client (with --oauth2). The CLI listens on it when it is a plain HTTP loopback URL with a port, e.g. http://localhost:8000/callback")

	// Disable parent pre-run that verifies if the API client is correctly initialized
	loginCmd.PersistentPreRun = func(cmd *cobra.Command, args []string) {}

	rootCmd.AddCommand(loginCmd)
}
