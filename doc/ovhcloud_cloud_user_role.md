## ovhcloud cloud user role

Manage the roles of users

### Options

```
  -h, --help   help for role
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

* [ovhcloud cloud user](ovhcloud_cloud_user.md)	 - Manage users in the given cloud project
* [ovhcloud cloud user role add](ovhcloud_cloud_user_role_add.md)	 - Add a role, given by name or by ID, to the given user
* [ovhcloud cloud user role delete](ovhcloud_cloud_user_role_delete.md)	 - Delete a role, given by name or by ID, from the given user
* [ovhcloud cloud user role list](ovhcloud_cloud_user_role_list.md)	 - List the roles of the given user
* [ovhcloud cloud user role set](ovhcloud_cloud_user_role_set.md)	 - Replace the roles of the given user

