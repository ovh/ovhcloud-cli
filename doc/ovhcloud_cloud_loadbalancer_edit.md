## ovhcloud cloud loadbalancer edit

Edit the given loadbalancer

```
ovhcloud cloud loadbalancer edit <loadbalancer_id> [flags]
```

### Options

```
      --description string   Description of the loadbalancer
      --detach-floating-ip   Detach the floating IP from the loadbalancer VIP
      --editor               Use a text editor to define parameters
  -h, --help                 help for edit
      --name string          Name of the loadbalancer
      --network-ip string    Existing floating IP to attach to the loadbalancer VIP, replacing the one attached if any
      --size string          Size of the loadbalancer (SMALL, MEDIUM, LARGE, XL). A different size resizes the loadbalancer in place and can briefly interrupt traffic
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

* [ovhcloud cloud loadbalancer](ovhcloud_cloud_loadbalancer.md)	 - Manage loadbalancers in the given cloud project

