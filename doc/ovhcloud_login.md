## ovhcloud login

Login to your OVHcloud account to create API credentials

```
ovhcloud login [flags]
```

### Examples

```
ovhcloud login
ovhcloud login --profile work
ovhcloud login --oauth2
```

### Options

```
  -h, --help                  help for login
      --oauth2                Log in through a browser with the OAuth2 authorization code flow, and store the access token
      --profile string        Store credentials under the given profile name
      --redirect-url string   Callback URL of the OAuth2 client (with --oauth2). The CLI listens on it when it is a plain HTTP loopback URL with a port, e.g. http://localhost:8000/callback (default "https://localhost/callback")
```

### Options inherited from parent commands

```
  -d, --debug           Activate debug mode (will log all HTTP requests details)
  -e, --ignore-errors   Ignore errors in API calls when it is not fatal to the execution
  -o, --output string   Output format: json, yaml, interactive, or a custom format expression (using https://github.com/PaesslerAG/gval syntax)
                        Examples:
                          --output json
                          --output yaml
                          --output interactive
                          --output 'id' (to extract a single field)
                          --output 'nested.field.subfield' (to extract a nested field)
                          --output '[id, "name"]' (to extract multiple fields as an array)
                          --output '{"newKey": oldKey, "otherKey": nested.field}' (to extract and rename fields in an object)
                          --output 'name+","+type' (to extract and concatenate fields in a string)
                          --output '(nbFieldA + nbFieldB) * 10' (to compute values from numeric fields)
```

### SEE ALSO

* [ovhcloud](ovhcloud.md)	 - CLI to manage your OVHcloud services

