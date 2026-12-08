// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package login

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ovh/ovhcloud-cli/internal/config"
	"github.com/ovh/ovhcloud-cli/internal/display"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	serviceconfig "github.com/ovh/ovhcloud-cli/internal/services/config"
	"golang.org/x/term"
)

const (
	// OAuth2ClientIDEnv and OAuth2ClientSecretEnv hold the OAuth2 client used
	// to log in. They are not OVH_CLIENT_ID and OVH_CLIENT_SECRET, which are
	// the credentials of a service account (client credentials flow).
	OAuth2ClientIDEnv     = "OVH_OAUTH2_CLIENT_ID"
	OAuth2ClientSecretEnv = "OVH_OAUTH2_CLIENT_SECRET"

	// DefaultOAuth2RedirectURL is a callback URL nothing listens on: the
	// browser fails to load it, and the user pastes it back in the terminal.
	DefaultOAuth2RedirectURL = "https://localhost/callback"

	oauth2CallbackTimeout = 5 * time.Minute
)

var (
	// LoginOAuth2Flag is set by the --oauth2 flag on the login command.
	LoginOAuth2Flag bool

	// LoginOAuth2RedirectURLFlag is set by the --redirect-url flag on the login command.
	LoginOAuth2RedirectURLFlag string

	// oauth2Endpoints holds the authorization and token endpoints of each
	// API endpoint, as published in their /.well-known/openid-configuration.
	oauth2Endpoints = map[string]oauth2Endpoint{
		"ovh-eu": {"https://www.ovh.com/auth/oauth2/authorize", "https://www.ovh.com/auth/oauth2/token"},
		"ovh-ca": {"https://ca.ovh.com/auth/oauth2/authorize", "https://ca.ovh.com/auth/oauth2/token"},
		"ovh-us": {"https://us.ovhcloud.com/auth/oauth2/authorize", "https://us.ovhcloud.com/auth/oauth2/token"},
	}

	// credentialKeysReplacedByAccessToken are removed from the section the
	// access token is written to: only one authentication method can be set.
	credentialKeysReplacedByAccessToken = append([]string{"client_id", "client_secret"}, config.CredentialKeys...)
)

type oauth2Endpoint struct {
	authorizeURL string
	tokenURL     string
}

type oauth2Token struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// loginOAuth2 logs the user in with the OAuth2 authorization code flow: the
// user authenticates in a browser, and the CLI stores the access token it
// gets in exchange for the authorization code.
func loginOAuth2() {
	endpointName := os.Getenv("OVH_ENDPOINT")
	if endpointName == "" && flags.CliConfig != nil {
		endpointName = flags.CliConfig.Section("default").Key("endpoint").String()
	}
	if endpointName == "" {
		endpointName = "ovh-eu"
	}

	endpoint, ok := oauth2Endpoints[endpointName]
	if !ok {
		display.OutputError(&flags.OutputFormatConfig, "OAuth2 login is not available for endpoint %q", endpointName)
		return
	}

	redirectURL, err := url.Parse(LoginOAuth2RedirectURLFlag)
	if err != nil || redirectURL.Host == "" {
		display.OutputError(&flags.OutputFormatConfig, "invalid redirect URL %q", LoginOAuth2RedirectURLFlag)
		return
	}

	reader := bufio.NewReader(os.Stdin)

	clientID := os.Getenv(OAuth2ClientIDEnv)
	if clientID == "" {
		if clientID, err = promptLine(reader, "OAuth2 client ID: "); err != nil || clientID == "" {
			display.OutputError(&flags.OutputFormatConfig, "no OAuth2 client ID provided")
			return
		}
	}

	clientSecret := os.Getenv(OAuth2ClientSecretEnv)
	if clientSecret == "" {
		if clientSecret, err = promptSecret(reader, "OAuth2 client secret: "); err != nil || clientSecret == "" {
			display.OutputError(&flags.OutputFormatConfig, "no OAuth2 client secret provided")
			return
		}
	}

	state, verifier := randomString(), randomString()
	authorizeURL := buildAuthorizeURL(endpoint.authorizeURL, clientID, redirectURL.String(), state, verifier)

	var callback url.Values
	if isLoopbackHTTP(redirectURL) {
		// The authorization server redirects the browser to a local port
		fmt.Fprintf(os.Stderr, "Open the following URL in a browser to log in:\n\n%s\n\nWaiting for the login to complete...\n", authorizeURL)
		ctx, cancel := context.WithTimeout(context.Background(), oauth2CallbackTimeout)
		defer cancel()
		callback, err = waitForCallback(ctx, redirectURL)
	} else {
		// Nothing can listen on the redirect URL: the user copies it from the browser
		fmt.Fprintf(os.Stderr, "Open the following URL in a browser to log in:\n\n%s\n\n", authorizeURL)
		fmt.Fprintf(os.Stderr, "The browser is then redirected to %s, which fails to load: this is expected.\n", redirectURL)
		var pasted string
		if pasted, err = promptLine(reader, "Paste the URL of the address bar here: "); err == nil {
			callback, err = parseCallbackURL(pasted)
		}
	}
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to get the authorization code: %s", err)
		return
	}

	code, err := authorizationCode(callback, state)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "login failed: %s", err)
		return
	}

	token, err := exchangeCode(endpoint.tokenURL, clientID, clientSecret, redirectURL.String(), code, verifier)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to get an access token: %s", err)
		return
	}

	newConfigFile := flags.CliConfigPath == ""
	if !selectConfigPath() {
		return
	}

	if err := storeAccessToken(endpointName, token.AccessToken); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to write configuration: %s", err)
		return
	}

	if newConfigFile {
		restrictConfigFilePermissions()
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "Access token saved to %s, valid for %s", flags.CliConfigPath, time.Duration(token.ExpiresIn)*time.Second)
}

// storeAccessToken writes the access token to the profile given by --profile,
// or to the section of the endpoint, in place of any other credentials.
func storeAccessToken(endpointName, accessToken string) error {
	if LoginProfileFlag != "" {
		if config.IsDefaultProfile(LoginProfileFlag) {
			return fmt.Errorf("%q is a reserved profile name, please choose a different name", config.DefaultProfileName)
		}

		section := flags.CliConfig.Section(config.ProfileSectionName(LoginProfileFlag))
		for _, key := range credentialKeysReplacedByAccessToken {
			section.DeleteKey(key)
		}

		if err := config.SetProfileConfigValue(flags.CliConfig, flags.CliConfigPath, LoginProfileFlag, "endpoint", endpointName); err != nil {
			return err
		}
		if err := config.SetProfileConfigValue(flags.CliConfig, flags.CliConfigPath, LoginProfileFlag, "access_token", accessToken); err != nil {
			return err
		}

		// If no active profile is set yet, set this one as active
		if !config.IsProfileMode(flags.CliConfig, "") {
			return config.SetActiveProfile(flags.CliConfig, flags.CliConfigPath, LoginProfileFlag)
		}
		return nil
	}

	serviceconfig.SetEndpoint(nil, []string{strings.ToUpper(strings.TrimPrefix(endpointName, "ovh-"))})

	section := flags.CliConfig.Section(endpointName)
	for _, key := range credentialKeysReplacedByAccessToken {
		section.DeleteKey(key)
	}

	return config.SetConfigValue(flags.CliConfig, flags.CliConfigPath, endpointName, "access_token", accessToken)
}

// buildAuthorizeURL returns the URL the user opens to log in. The code
// challenge is the S256 one of the given verifier (PKCE).
func buildAuthorizeURL(authorizeURL, clientID, redirectURL, state, verifier string) string {
	challenge := sha256.Sum256([]byte(verifier))

	query := url.Values{}
	query.Set("response_type", "code")
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURL)
	query.Set("scope", "all")
	query.Set("state", state)
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	query.Set("code_challenge_method", "S256")

	return authorizeURL + "?" + query.Encode()
}

// isLoopbackHTTP tells whether the CLI can listen on the redirect URL: plain
// HTTP on the loopback interface, with an explicit port.
func isLoopbackHTTP(redirectURL *url.URL) bool {
	if redirectURL.Scheme != "http" || redirectURL.Port() == "" {
		return false
	}

	host := redirectURL.Hostname()
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// waitForCallback listens on the redirect URL and returns the query
// parameters of the first request it receives on its path.
func waitForCallback(ctx context.Context, redirectURL *url.URL) (url.Values, error) {
	listener, err := net.Listen("tcp", redirectURL.Host)
	if err != nil {
		return nil, fmt.Errorf("cannot listen on %s: %w", redirectURL.Host, err)
	}

	path := redirectURL.Path
	if path == "" {
		path = "/"
	}

	received := make(chan url.Values, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintln(w, "You can close this page and go back to the terminal.")
		select {
		case received <- r.URL.Query():
		default:
		}
	})

	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go server.Serve(listener) //nolint:errcheck
	defer server.Close()

	select {
	case query := <-received:
		return query, nil
	case <-ctx.Done():
		return nil, errors.New("timed out waiting for the browser to come back")
	}
}

// parseCallbackURL returns the query parameters of the URL the browser was
// redirected to, as pasted by the user.
func parseCallbackURL(pasted string) (url.Values, error) {
	callbackURL, err := url.Parse(strings.TrimSpace(pasted))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	return callbackURL.Query(), nil
}

// authorizationCode extracts the authorization code from the parameters of
// the callback, after checking they answer the request identified by state.
func authorizationCode(callback url.Values, state string) (string, error) {
	if errorCode := callback.Get("error"); errorCode != "" {
		if description := callback.Get("error_description"); description != "" {
			return "", fmt.Errorf("%s (%s)", errorCode, description)
		}
		return "", errors.New(errorCode)
	}

	code := callback.Get("code")
	if code == "" {
		return "", errors.New("no authorization code in the URL")
	}

	if callback.Get("state") != state {
		return "", errors.New("the URL does not belong to this login (state mismatch)")
	}

	return code, nil
}

// exchangeCode exchanges an authorization code for an access token.
func exchangeCode(tokenURL, clientID, clientSecret, redirectURL, code, verifier string) (*oauth2Token, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURL)
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("code_verifier", verifier)

	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.PostForm(tokenURL, form)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	if response.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &failure) == nil && failure.Error != "" {
			return nil, fmt.Errorf("%s (HTTP %d)", failure.Error, response.StatusCode)
		}
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}

	var token oauth2Token
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, fmt.Errorf("invalid token response: %w", err)
	}
	if token.AccessToken == "" {
		return nil, errors.New("no access token in the response")
	}

	return &token, nil
}

// randomString returns 32 random bytes, base64url encoded: usable as a state
// and as a PKCE code verifier.
func randomString() string {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		panic(err)
	}

	return base64.RawURLEncoding.EncodeToString(buffer)
}

func promptLine(reader *bufio.Reader, prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)

	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}

	return strings.TrimSpace(line), nil
}

// promptSecret reads a line without echoing it when the standard input is a terminal.
func promptSecret(reader *bufio.Reader, prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return promptLine(reader, prompt)
	}

	fmt.Fprint(os.Stderr, prompt)
	secret, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)

	return strings.TrimSpace(string(secret)), err
}
