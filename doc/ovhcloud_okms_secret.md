## ovhcloud okms secret

Manage the secrets of the given OKMS

### Options

```
  -h, --help   help for secret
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

* [ovhcloud okms](ovhcloud_okms.md)	 - Retrieve information and manage your OKMS (Key Management Services)
* [ovhcloud okms secret create](ovhcloud_okms_secret_create.md)	 - Create a secret in the given OKMS
* [ovhcloud okms secret delete](ovhcloud_okms_secret_delete.md)	 - Delete the given secret and all its versions
* [ovhcloud okms secret edit](ovhcloud_okms_secret_edit.md)	 - Edit the metadata of the given secret, or create a new version of it
* [ovhcloud okms secret get](ovhcloud_okms_secret_get.md)	 - Get the given secret
* [ovhcloud okms secret list](ovhcloud_okms_secret_list.md)	 - List the secrets of the given OKMS
* [ovhcloud okms secret version](ovhcloud_okms_secret_version.md)	 - Manage the versions of the given secret

