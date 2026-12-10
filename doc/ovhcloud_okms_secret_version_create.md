## ovhcloud okms secret version create

Create a new version of the given secret

### Synopsis

Use this command to create a new version of the given secret.
The data of the version is never given on the command line. There are two ways to define it:

1. Using a configuration file:

	ovhcloud okms secret version create <okms_id> <secret_path> --init-file ./params.json
	ovhcloud okms secret version create <okms_id> <secret_path> --from-file ./params.json

  Note that you can also pipe the content of the parameters file, like the following:

	cat ./params.json | ovhcloud okms secret version create <okms_id> <secret_path>

2. Using your default text editor:

	ovhcloud okms secret version create <okms_id> <secret_path> --editor

```
ovhcloud okms secret version create <okms_id> <secret_path> [flags]
```

### Options

```
      --cas int            Version the secret is expected to be at (check-and-set), the creation is refused otherwise
      --editor             Use a text editor to define parameters
      --from-file string   File containing parameters
  -h, --help               help for create
      --init-file string   Create a file with example parameters
      --replace            Replace parameters file if it already exists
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

* [ovhcloud okms secret version](ovhcloud_okms_secret_version.md)	 - Manage the versions of the given secret

