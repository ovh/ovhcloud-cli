## Authenticating the CLI

OVHcloud CLI requires authentication to be able to make API calls.
There are three ways to define your credentials:
- Using a configuration file
- Using environment variables
- Running the `ovhcloud login` command

The following sections explain how to define the authentication parameters and the
available authentication flows.

### Configuration file

The CLI will successively attempt to locate a configuration file in:

1. Current working directory: ``./ovh.conf``
2. Current user's home directory: ``~/.ovh.conf``
3. System wide configuration: ``/etc/ovh.conf``

It is an `ini` file having the following structure:

```ini
[default]
; general configuration: default endpoint
endpoint=ovh-eu

[ovh-eu]
; configuration specific to 'ovh-eu' endpoint
; see the following section of the documentation to check the available keys
client_id=my_client_id
client_secret=my_client_secret

[ovh-cli]
default_cloud_project=my_cloud_project
```

### Authentication means

`ovhcloud` supports two forms of authentication:
- Application key, application secret & consumer key
- OAuth2, using scoped service accounts
- OAuth2 login through a browser, which stores a short-lived access token

#### Application Key/Application Secret/Consumer Key

This is the authentication mean that can be defined interactively using command `ovhcloud login`. Once
you visited the credentials creation page and filled the fields in the CLI, the credentials will be saved in
your configuration file.

Alternatively, you can define the credentials manually.
The CLI will first look for `OVH_ENDPOINT`, `OVH_APPLICATION_KEY`, `OVH_APPLICATION_SECRET` and
`OVH_CONSUMER_KEY` environment variables. If some of these parameters are not
provided, it will look for a configuration file of the form:

```ini
[default]
endpoint=ovh-eu

[ovh-eu]
application_key=my_app_key
application_secret=my_application_secret
consumer_key=my_consumer_key
```

Depending on the API you want to use, you may set the `endpoint` to:

* `ovh-eu` for OVHcloud Europe API
* `ovh-us` for OVHcloud US API
* `ovh-ca` for OVHcloud Canada API
* `soyoustart-eu` for So you Start Europe API
* `soyoustart-ca` for So you Start Canada API
* `kimsufi-eu` for Kimsufi Europe API
* `kimsufi-ca` for Kimsufi Canada API
* Or any arbitrary URL to use in a test for example

#### OAuth2

First, you need to generate a pair of valid `client_id` and `client_secret`: you
can proceed by [following this documentation](https://help.ovhcloud.com/csm/en-manage-service-account?id=kb_article_view&sysparm_article=KB0059343).

Once you have retrieved your `client_id` and `client_secret`, you can create or edit the configuration file of the CLI:

```ini
[default]
endpoint=ovh-eu

[ovh-eu]
client_id=my_client_id
client_secret=my_client_secret
```

It is also possible to use the environment variables `OVH_ENDPOINT`, `OVH_CLIENT_ID` and `OVH_CLIENT_SECRET`.

Depending on the API you want to use, you may set the `endpoint` to:

* `ovh-eu` for OVHcloud Europe API
* `ovh-us` for OVHcloud US API
* `ovh-ca` for OVHcloud Canada API

#### OAuth2 login through a browser

`ovhcloud login --oauth2` logs you in with the OAuth2 *authorization code* flow: you authenticate in a browser, with your SSO if your account has one, and the CLI stores an access token that acts on your behalf. Nothing long-lived is written to the configuration file.

It needs an OAuth2 client of the `AUTHORIZATION_CODE` flow, which holds no permission by itself:

```sh
ovhcloud account api oauth2 client create \
    --name my-cli \
    --description "CLI login" \
    --flow AUTHORIZATION_CODE \
    --callback-urls https://localhost/callback
```

The client ID and the client secret are read from the `OVH_OAUTH2_CLIENT_ID` and `OVH_OAUTH2_CLIENT_SECRET` environment variables, or asked for.

```sh
ovhcloud login --oauth2
```

The CLI prints the URL to open. Once you are logged in, the browser is redirected to the callback URL of the client, and the CLI gets the authorization code back from it:

- `https://localhost/callback` (default): nothing listens there, the browser fails to load the page. Paste the URL of its address bar in the terminal.
- a plain HTTP loopback URL with a port, such as `http://localhost:8000/callback`, given with `--redirect-url`: the CLI listens on it, there is nothing to paste. OAuth2 clients do not accept such callback URLs yet, see [ovh/public-cloud-roadmap#1333](https://github.com/ovh/public-cloud-roadmap/issues/1333).

The access token is written to the section of the endpoint, or to the profile given with `--profile`, in place of the credentials it held:

```ini
[default]
endpoint=ovh-eu

[ovh-eu]
access_token=my_access_token
```

It expires after a day: run `ovhcloud login --oauth2` again.

### Custom HTTP headers

When using a custom endpoint (an arbitrary URL instead of one of the built-in regions), that endpoint may
require extra HTTP headers to be sent on every API request (e.g. an internal routing header). You can
declare them either interactively during `ovhcloud login` (when picking "Custom endpoint", an optional
"Custom headers" field accepts a comma-separated `Name: value` list), or afterwards with:

```sh
ovhcloud config set-header X-Routing-Key abc123
ovhcloud config unset-header X-Routing-Key
```

These commands apply to the currently active endpoint (or active profile, if you're using
[profiles](./profiles.md)). Headers are stored in the configuration file next to the endpoint's
credentials, as `header.<Name>` keys:

```ini
[https://api.eu.ovhcloud.com/1.0]
application_key=my_app_key
application_secret=my_application_secret
consumer_key=my_consumer_key
header.X-Routing-Key=abc123
```

### Region/company limitations

~> **WARNING**: some products are not available for `soyoustart` and `kimsufi`, or for some endpoints. If you try to use a product that is not available, you will encounter the following error: `Client::NotFound: "Got an invalid (or empty) URL"`.