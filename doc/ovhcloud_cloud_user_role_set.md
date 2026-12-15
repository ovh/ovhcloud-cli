## ovhcloud cloud user role set

Replace the roles of the given user

### Synopsis

Replace the roles of the given user with the given ones, by name or by ID.

Given no role, the user is left without any: a user created without a role is
given the "administrator" one.

```
ovhcloud cloud user role set <user_id> [<role>...] [flags]
```

### Examples

```
  # Give two roles to a user, and only these
  ovhcloud cloud user role set 123456 objectstore_operator compute_operator

  # Remove all the roles of a user
  ovhcloud cloud user role set 123456
```

### Options

```
  -h, --help   help for set
```

### Options inherited from parent commands

```
      --cloud-project string   Cloud project ID
  -d, --debug                  Activate debug mode (will log all HTTP requests details)
  -e, --ignore-errors          Ignore errors in API calls when it is not fatal to the execution
  -o, --output string          Output format: json, yaml, interactive, or a custom format expression (using https://github.com/PaesslerAG/gval syntax)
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
      --profile string         Use a specific profile from the configuration file
```

### SEE ALSO

* [ovhcloud cloud user role](ovhcloud_cloud_user_role.md)	 - Manage the roles of users

