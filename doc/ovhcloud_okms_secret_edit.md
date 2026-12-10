## ovhcloud okms secret edit

Edit the metadata of the given secret, or create a new version of it

### Synopsis

Use this command to edit the metadata of the given secret, to create a new version of it, or both.
Only the given parameters are updated.

The metadata can be given with flags:

	ovhcloud okms secret edit <okms_id> <secret_path> --max-versions 10

The data of a new version is given in a file, never on the command line:

	ovhcloud okms secret edit <okms_id> <secret_path> --from-file ./params.json

with a content such as:

	{"version": {"data": {"username": "admin", "password": "changeme"}}}

```
ovhcloud okms secret edit <okms_id> <secret_path> [flags]
```

### Options

```
      --cas int                           Version the secret is expected to be at (check-and-set), the update is refused otherwise
      --cas-required                      Require the version the secret is expected to be at (check-and-set) on each update
      --custom-metadata stringToString    Custom metadata key-value pairs (e.g. --custom-metadata env=prod,team=ops) (default [])
      --deactivate-version-after string   Duration after which a version is deactivated (e.g. 10h30m10s), 0s to apply the OKMS configuration
      --editor                            Use a text editor to define parameters
      --from-file string                  File containing parameters
  -h, --help                              help for edit
      --max-versions int                  Number of versions to keep, 0 to apply the OKMS configuration
```

### Options inherited from parent commands

```
  -d, --debug            Activate debug mode (will log all HTTP requests details)
  -e, --ignore-errors    Ignore errors in API calls when it is not fatal to the execution
  -o, --output string    Output format: json, yaml, interactive, or a custom format expression (using https://github.com/PaesslerAG/gval syntax)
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
      --profile string   Use a specific profile from the configuration file
```

### SEE ALSO

* [ovhcloud okms secret](ovhcloud_okms_secret.md)	 - Manage the secrets of the given OKMS

