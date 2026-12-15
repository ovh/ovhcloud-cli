## ovhcloud okms secret version

Manage the versions of the given secret

### Options

```
  -h, --help   help for version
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
* [ovhcloud okms secret version create](ovhcloud_okms_secret_version_create.md)	 - Create a new version of the given secret
* [ovhcloud okms secret version edit](ovhcloud_okms_secret_version_edit.md)	 - Edit the state of the given version of a secret
* [ovhcloud okms secret version get](ovhcloud_okms_secret_version_get.md)	 - Get the given version of a secret
* [ovhcloud okms secret version list](ovhcloud_okms_secret_version_list.md)	 - List the versions of the given secret

