## ovhcloud cloud instance reinstall

Reinstall the given instance

### Synopsis

Use this command to reinstall the given instance. All data on its root disk is lost.
API v2 reinstalls only when the image or the userData (base64 cloud-init) changes.

There are four ways to define the parameters:
(the following examples assume that you have already configured your default cloud project using "ovhcloud config set default_cloud_project <project_id>")

1. Using only CLI flags:

	ovhcloud cloud instance reinstall c7e272d4-4c11-11f0-bf07-0050568ce122 --image <image_id>

2. Using the interactive image selector:

	ovhcloud cloud instance reinstall c7e272d4-4c11-11f0-bf07-0050568ce122 --image-selector

3. Using a file (image, userData; add targetSpec.flavor.id to resize too), or its content on stdin; --image overrides its image:

	ovhcloud cloud instance reinstall --init-file ./reinstall.json
	ovhcloud cloud instance reinstall c7e272d4-4c11-11f0-bf07-0050568ce122 --from-file ./reinstall.json

4. Using your default text editor:

	ovhcloud cloud instance reinstall c7e272d4-4c11-11f0-bf07-0050568ce122 --editor


```
ovhcloud cloud instance reinstall <instance_id> [flags]
```

### Options

```
      --editor             Use a text editor to define parameters
      --from-file string   File containing parameters
  -h, --help               help for reinstall
      --image string       Image to use for reinstallation
      --image-selector     Use the interactive image selector to define installation parameters
      --init-file string   Create a file with example parameters
      --replace            Replace parameters file if it already exists
      --wait               Wait for reinstall to be done before exiting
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

* [ovhcloud cloud instance](ovhcloud_cloud_instance.md)	 - Manage instances in the given cloud project

