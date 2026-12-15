// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package login

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxatome/go-testdeep/td"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	"gopkg.in/ini.v1"
)

func TestBuildAuthorizeURL(t *testing.T) {
	got, err := url.Parse(buildAuthorizeURL("https://auth.example/authorize", "EU.client", "https://localhost/callback", "the-state", "the-verifier"))
	td.Require(t).CmpNoError(err)

	challenge := sha256.Sum256([]byte("the-verifier"))

	td.Cmp(t, got.Scheme+"://"+got.Host+got.Path, "https://auth.example/authorize")
	td.Cmp(t, got.Query(), url.Values{
		"response_type":         {"code"},
		"client_id":             {"EU.client"},
		"redirect_uri":          {"https://localhost/callback"},
		"scope":                 {"all"},
		"state":                 {"the-state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	})
}

func TestIsLoopbackHTTP(t *testing.T) {
	for redirectURL, expected := range map[string]bool{
		"http://localhost:8000/callback": true,
		"http://127.0.0.1:8000/callback": true,
		"http://[::1]:8000/callback":     true,
		// No port to listen on
		"http://localhost/callback": false,
		// The CLI has no certificate a browser trusts
		"https://localhost:8000/callback": false,
		"https://localhost/callback":      false,
		// Not the loopback interface
		"http://example.com:8000/callback": false,
		"http://192.168.1.10:8000/":        false,
	} {
		parsed, err := url.Parse(redirectURL)
		td.Require(t).CmpNoError(err)
		td.Cmp(t, isLoopbackHTTP(parsed), expected, redirectURL)
	}
}

func TestAuthorizationCode(t *testing.T) {
	callback, err := parseCallbackURL("  https://localhost/callback?code=the-code&state=the-state\n")
	td.Require(t).CmpNoError(err)

	code, err := authorizationCode(callback, "the-state")
	td.Require(t).CmpNoError(err)
	td.Cmp(t, code, "the-code")
}

func TestAuthorizationCode_Errors(t *testing.T) {
	for pasted, expected := range map[string]string{
		"https://localhost/callback?error=access_denied&state=the-state":                                 "access_denied",
		"https://localhost/callback?error=invalid_scope&error_description=unknown+scope&state=the-state": "invalid_scope (unknown scope)",
		"https://localhost/callback?state=the-state":                                                     "no authorization code in the URL",
		"https://localhost/callback?code=the-code&state=another-state":                                   "the URL does not belong to this login (state mismatch)",
		"https://localhost/callback?code=the-code":                                                       "the URL does not belong to this login (state mismatch)",
		"": "no authorization code in the URL",
	} {
		callback, err := parseCallbackURL(pasted)
		td.Require(t).CmpNoError(err)

		_, err = authorizationCode(callback, "the-state")
		td.CmpString(t, err, expected, pasted)
	}
}

func TestExchangeCode(t *testing.T) {
	var form url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		td.CmpNoError(t, r.ParseForm())
		form = r.PostForm
		fmt.Fprint(w, `{"access_token":"the-token","token_type":"Bearer","expires_in":86399,"refresh_token":"ignored","scope":"all"}`)
	}))
	defer server.Close()

	token, err := exchangeCode(server.URL, "EU.client", "the-secret", "https://localhost/callback", "the-code", "the-verifier")
	td.Require(t).CmpNoError(err)
	td.Cmp(t, token, &oauth2Token{AccessToken: "the-token", ExpiresIn: 86399})
	td.Cmp(t, form, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {"the-code"},
		"redirect_uri":  {"https://localhost/callback"},
		"client_id":     {"EU.client"},
		"client_secret": {"the-secret"},
		"code_verifier": {"the-verifier"},
	})
}

func TestExchangeCode_Errors(t *testing.T) {
	for body, expected := range map[string]string{
		`{"error":"invalid_grant"}`: "invalid_grant (HTTP 400)",
		`not json`:                  "HTTP 400",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, body)
		}))

		_, err := exchangeCode(server.URL, "EU.client", "the-secret", "https://localhost/callback", "the-code", "the-verifier")
		td.CmpString(t, err, expected)

		server.Close()
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"token_type":"Bearer"}`)
	}))
	defer server.Close()

	_, err := exchangeCode(server.URL, "EU.client", "the-secret", "https://localhost/callback", "the-code", "the-verifier")
	td.CmpString(t, err, "no access token in the response")
}

// freeLoopbackURL returns a redirect URL on a local port nothing listens on.
func freeLoopbackURL(t *testing.T) *url.URL {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	td.Require(t).CmpNoError(err)
	address := listener.Addr().String()
	td.Require(t).CmpNoError(listener.Close())

	redirectURL, err := url.Parse("http://" + address + "/callback")
	td.Require(t).CmpNoError(err)

	return redirectURL
}

func TestWaitForCallback(t *testing.T) {
	redirectURL := freeLoopbackURL(t)

	go func() {
		// Wait for the listener, then act as the browser coming back
		for range 50 {
			response, err := http.Get(redirectURL.String() + "?code=the-code&state=the-state")
			if err == nil {
				response.Body.Close()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	callback, err := waitForCallback(ctx, redirectURL)
	td.Require(t).CmpNoError(err)
	td.Cmp(t, callback, url.Values{"code": {"the-code"}, "state": {"the-state"}})
}

func TestWaitForCallback_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := waitForCallback(ctx, freeLoopbackURL(t))
	td.CmpString(t, err, "timed out waiting for the browser to come back")
}

// useConfigFile makes the CLI use a configuration file with the given content.
func useConfigFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "ovh.conf")
	td.Require(t).CmpNoError(os.WriteFile(path, []byte(content), 0600))

	cfg, err := ini.Load(path)
	td.Require(t).CmpNoError(err)

	oldConfig, oldPath, oldProfile := flags.CliConfig, flags.CliConfigPath, LoginProfileFlag
	flags.CliConfig, flags.CliConfigPath = cfg, path
	t.Cleanup(func() { flags.CliConfig, flags.CliConfigPath, LoginProfileFlag = oldConfig, oldPath, oldProfile })

	return path
}

func TestStoreAccessToken_Endpoint(t *testing.T) {
	path := useConfigFile(t, `
[ovh-eu]
application_key=ak
application_secret=as
consumer_key=ck
client_id=id
client_secret=secret

[ovh-cli]
default_cloud_project=project
`)

	td.Require(t).CmpNoError(storeAccessToken("ovh-eu", "the-token"))

	cfg, err := ini.Load(path)
	td.Require(t).CmpNoError(err)
	td.Cmp(t, cfg.Section("default").Key("endpoint").String(), "ovh-eu")
	td.Cmp(t, cfg.Section("ovh-eu").KeysHash(), map[string]string{"access_token": "the-token"})
	td.Cmp(t, cfg.Section("ovh-cli").Key("default_cloud_project").String(), "project")
}

func TestStoreAccessToken_Profile(t *testing.T) {
	path := useConfigFile(t, `
[profile:work]
endpoint=ovh-ca
application_key=ak
application_secret=as
consumer_key=ck
default_cloud_project=project
`)
	LoginProfileFlag = "work"

	td.Require(t).CmpNoError(storeAccessToken("ovh-eu", "the-token"))

	cfg, err := ini.Load(path)
	td.Require(t).CmpNoError(err)
	td.Cmp(t, cfg.Section("profile:work").KeysHash(), map[string]string{
		"endpoint":              "ovh-eu",
		"access_token":          "the-token",
		"default_cloud_project": "project",
	})
	td.Cmp(t, cfg.Section("default").Key("profile").String(), "work")
}
