## ovhcloud okms secret create

Create a secret in the given OKMS

### Synopsis

Use this command to create a secret in the given OKMS.
The data of the secret is never given on the command line. There are two ways to define the creation parameters:

1. Using a configuration file:

  First you can generate an example of parameters file using the following command:

	ovhcloud okms secret create <okms_id> --init-file ./params.json

  You will be able to choose from several examples of parameters. Once an example has been selected, the content is written in the given file.
  After editing the file to set the correct creation parameters, run:

	ovhcloud okms secret create <okms_id> --from-file ./params.json

  Note that you can also pipe the content of the parameters file, like the following:

	cat ./params.json | ovhcloud okms secret create <okms_id>

  The flags override the parameters of the file:

	ovhcloud okms secret create <okms_id> --from-file ./params.json --path my/secret

2. Using your default text editor:

	ovhcloud okms secret create <okms_id> --editor

  You will be able to choose from several examples of parameters. Once an example has been selected, the CLI will open your
  default text editor to update the parameters. When saving the file, the creation will start.

```
ovhcloud okms secret create <okms_id> [flags]
```

### Options

```
      --cas-required                      Require the version the secret is expected to be at (check-and-set) on each update
      --custom-metadata stringToString    Custom metadata key-value pairs (e.g. --custom-metadata env=prod,team=ops) (default [])
      --deactivate-version-after string   Duration after which a version is deactivated (e.g. 10h30m10s), 0s to apply the OKMS configuration
      --editor                            Use a text editor to define parameters
      --from-file string                  File containing parameters
  -h, --help                              help for create
      --init-file string                  Create a file with example parameters
      --max-versions int                  Number of versions to keep, 0 to apply the OKMS configuration
      --path string                       Path of the secret
      --replace                           Replace parameters file if it already exists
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

