// SPDX-FileCopyrightText: 2025 OVH SAS <opensource@ovh.net>
//
// SPDX-License-Identifier: Apache-2.0

package cloud

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ovh/ovhcloud-cli/internal/assets"
	"github.com/ovh/ovhcloud-cli/internal/display"
	"github.com/ovh/ovhcloud-cli/internal/editor"
	filtersLib "github.com/ovh/ovhcloud-cli/internal/filters"
	"github.com/ovh/ovhcloud-cli/internal/flags"
	httpLib "github.com/ovh/ovhcloud-cli/internal/http"
	"github.com/ovh/ovhcloud-cli/internal/openapi"
	"github.com/ovh/ovhcloud-cli/internal/services/common"
	"github.com/ovh/ovhcloud-cli/internal/utils"
	"github.com/spf13/cobra"
)

var (
	cloudprojectInstanceColumnsToDisplay = []string{
		"id",
		"targetSpec.name name",
		"targetSpec.location.region region",
		"targetSpec.powerState powerState",
		"resourceStatus status",
	}

	//go:embed templates/cloud_instance.tmpl
	cloudInstanceTemplate string

	//go:embed templates/cloud_instance_interface.tmpl
	cloudInstanceInterfaceTemplate string

	//go:embed templates/cloud_instance_application_access.tmpl
	cloudInstanceApplicationAccessTemplate string

	//go:embed templates/cloud_instance_autobackup.tmpl
	cloudInstanceAutobackupTemplate string

	// An autobackup cannot be edited: targetSpec holds its name, cron and rotation
	// and, unlike currentState, is set while the autobackup is CREATING. Only the
	// next execution is live state.
	autobackupColumnsToDisplay = []string{
		"id",
		"targetSpec.name name",
		"targetSpec.cron cron",
		"targetSpec.rotation rotation",
		"currentState.nextExecutionTime nextExecutionTime",
		"resourceStatus status",
	}

	//go:embed parameter-samples/instance-autobackup-create.json
	AutobackupCreationExample string

	// AutobackupCreateSpec is the API v2 autobackup creation body, filled by the
	// CLI flags. The instance and its region are set from the command argument.
	AutobackupCreateSpec struct {
		TargetSpec struct {
			Name      string `json:"name,omitempty"`
			ImageName string `json:"imageName,omitempty"`
			Cron      string `json:"cron,omitempty"`
			Rotation  int    `json:"rotation,omitempty"`
			Instance  struct {
				ID string `json:"id,omitempty"`
			} `json:"instance,omitzero"`
			Location struct {
				Region string `json:"region,omitempty"`
			} `json:"location,omitzero"`
			Distant struct {
				Region    string `json:"region,omitempty"`
				ImageName string `json:"imageName,omitempty"`
			} `json:"distant,omitzero"`
		} `json:"targetSpec"`
	}

	//go:embed templates/cloud_instance_group.tmpl
	cloudInstanceGroupTemplate string

	// Name, policy and region cannot change after creation, so targetSpec holds the same
	// values as currentState and, unlike currentState, is set while the group is CREATING.
	// "members" is computed by ListInstanceGroups: the number of instances in the
	// group (v1 showed the instance IDs, unreadable as a column once a group grows).
	instanceGroupColumnsToDisplay = []string{"id", "targetSpec.name name", "targetSpec.policy policy", "targetSpec.location.region region", "members", "resourceStatus status"}

	InstanceGroupType string

	//go:embed parameter-samples/instance-create.json
	CloudInstanceCreationExample string

	// CloudInstanceReinstallExample is written by reinstall --init-file (no checksum, networks or volumes).
	//go:embed parameter-samples/instance-reinstall.json
	CloudInstanceReinstallExample string

	// InstanceReinstallInitFile is the path given to reinstall --init-file.
	InstanceReinstallInitFile string

	// InstanceReinstallReplaceInitFile lets --init-file overwrite an existing file (--replace).
	InstanceReinstallReplaceInitFile bool

	// InstanceRebootType defines the type of reboot to perform on an instance.
	// It is set with a CLI flag.
	InstanceRebootType string

	// InstanceImageViaInteractiveSelector indicates whether to use an interactive image selector for installation.
	// It is set with a CLI flag.
	InstanceImageViaInteractiveSelector bool

	// InstanceFlavorViaInteractiveSelector indicates whether to use an interactive flavor selector for setting the instance flavor.
	// It is set with a CLI flag.
	InstanceFlavorViaInteractiveSelector bool

	// InstanceImage is the image to use for reinstallation or rescue mode.
	// It is set with a CLI flag.
	InstanceImageID string

	// InstanceCreationFlags holds the instance creation parameters given as CLI
	// flags. They are turned into an API v2 targetSpec by instanceCreationSpec.
	InstanceCreationFlags struct {
		AvailabilityZone string
		BootVolumeID     string
		FlavorID         string
		GroupID          string
		ImageID          string
		IP               string
		Name             string
		PrivateNetworkID string
		PrivateSubnetID  string
		PublicNetwork    bool
		SSHKeyName       string
		UserData         string
	}

	// Name, instance and region cannot change after creation: targetSpec holds them
	// and, unlike currentState, is set while the snapshot is CREATING.
	instanceSnapshotColumnsToDisplay = []string{
		"id",
		"targetSpec.name name",
		"targetSpec.instance.id instanceId",
		"targetSpec.location.region region",
		"currentState.status snapshotStatus",
		"resourceStatus status",
	}

	InstanceSnapshotSpec struct {
		SnapshotName        string `json:"snapshotName,omitempty"`
		DistantSnapshotName string `json:"distantSnapshotName,omitempty"`
		DistantRegionName   string `json:"distantRegionName,omitempty"`
	}
)

func instanceV2Endpoint(projectID string) string {
	return fmt.Sprintf("/v2/publicCloud/project/%s/compute/instance", projectID)
}

func ListInstances(_ *cobra.Command, _ []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}
	common.ManageListRequestNoExpand(instanceV2Endpoint(projectID), cloudprojectInstanceColumnsToDisplay, flags.GenericFilters)
}

func GetInstance(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}
	common.ManageObjectRequest(instanceV2Endpoint(projectID), args[0], cloudInstanceTemplate)
}

// updateInstanceTargetSpec applies change to the targetSpec of the instance
// and PUTs it back. An error returned by change aborts the update before any
// write.
func updateInstanceTargetSpec(projectID, instanceID string, change func(targetSpec map[string]any) error) (map[string]any, error) {
	endpoint := fmt.Sprintf("%s/%s", instanceV2Endpoint(projectID), url.PathEscape(instanceID))

	var instance map[string]any
	if err := httpLib.Client.Get(endpoint, &instance); err != nil {
		return nil, fmt.Errorf("error fetching instance %q: %w", instanceID, err)
	}
	targetSpec, ok := instance["targetSpec"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("instance %q has no targetSpec", instanceID)
	}
	if err := change(targetSpec); err != nil {
		return nil, err
	}

	body, err := openapi.FilterEditableFields(
		assets.CloudV2OpenapiSchema,
		"/publicCloud/project/{projectId}/compute/instance/{instanceId}",
		"put",
		instance,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to extract writable properties: %w", err)
	}

	if err := httpLib.Client.Put(endpoint, body, nil); err != nil {
		return nil, fmt.Errorf("error updating instance %q: %w", instanceID, err)
	}

	return waitForInstanceIfRequested(endpoint)
}

// runInstanceAction triggers an imperative action (reboot, rescue, lock…) on
// the instance. When --wait is set, it returns the instance once ready.
func runInstanceAction(projectID, instanceID, actionType string, parameters map[string]any) (map[string]any, error) {
	endpoint := fmt.Sprintf("%s/%s", instanceV2Endpoint(projectID), url.PathEscape(instanceID))

	body := map[string]any{"type": actionType}
	if len(parameters) > 0 {
		body["parameters"] = parameters
	}

	if err := httpLib.Client.Post(endpoint+"/action", body, nil); err != nil {
		return nil, fmt.Errorf("error running action %s on instance %q: %w", actionType, instanceID, err)
	}

	return waitForInstanceIfRequested(endpoint)
}

func waitForInstanceIfRequested(endpoint string) (map[string]any, error) {
	if !flags.WaitForTask {
		return nil, nil
	}

	ready, err := waitForCloudResourceReady(endpoint, 10*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("failed to wait for instance to be ready: %w", err)
	}

	return ready, nil
}

// outputInstanceResult prints the message matching the --wait mode.
func outputInstanceResult(ready map[string]any, startedMessage, doneMessage string, args ...any) {
	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, nil, startedMessage, args...)
		return
	}
	display.OutputInfo(&flags.OutputFormatConfig, ready, doneMessage, args...)
}

func SetInstanceName(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	ready, err := updateInstanceTargetSpec(projectID, args[0], func(targetSpec map[string]any) error {
		targetSpec["name"] = args[1]
		return nil
	})
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	outputInstanceResult(ready, "✅ Instance %s renamed to %s", "✅ Instance %s renamed to %s", args[0], args[1])
}

func setInstancePowerState(args []string, powerState, startedMessage, doneMessage string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	ready, err := updateInstanceTargetSpec(projectID, args[0], func(targetSpec map[string]any) error {
		targetSpec["powerState"] = powerState
		return nil
	})
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	outputInstanceResult(ready, startedMessage, doneMessage, args[0])
}

func StartInstance(_ *cobra.Command, args []string) {
	setInstancePowerState(args, "ACTIVE", "⚡️ Instance %s starting…", "✅ Instance %s started")
}

func StopInstance(_ *cobra.Command, args []string) {
	setInstancePowerState(args, "SHUTOFF", "⚡️ Instance %s stopping…", "✅ Instance %s stopped")
}

func ShelveInstance(_ *cobra.Command, args []string) {
	setInstancePowerState(args, "SHELVED", "⚡️ Instance %s is being shelved…", "✅ Instance %s shelved")
}

func UnshelveInstance(_ *cobra.Command, args []string) {
	setInstancePowerState(args, "ACTIVE", "⚡️ Instance %s is being unshelved…", "✅ Instance %s unshelved")
}

func instanceAction(args []string, actionType string, parameters map[string]any, startedMessage, doneMessage string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	ready, err := runInstanceAction(projectID, args[0], actionType, parameters)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	outputInstanceResult(ready, startedMessage, doneMessage, args[0])
}

func RebootInstance(_ *cobra.Command, args []string) {
	if InstanceRebootType != "soft" && InstanceRebootType != "hard" {
		display.OutputError(&flags.OutputFormatConfig, "invalid reboot type: %q. Use 'soft' or 'hard'.", InstanceRebootType)
		return
	}

	instanceAction(args, "REBOOT", map[string]any{"hard": InstanceRebootType == "hard"},
		"⚡️ Instance %s is rebooting…", "✅ Instance %s rebooted")
}

func LockInstance(_ *cobra.Command, args []string) {
	instanceAction(args, "LOCK", nil, "⚡️ Instance %s is being locked…", "✅ Instance %s locked")
}

func UnlockInstance(_ *cobra.Command, args []string) {
	instanceAction(args, "UNLOCK", nil, "⚡️ Instance %s is being unlocked…", "✅ Instance %s unlocked")
}

func CreateInstance(cmd *cobra.Command, args []string) {
	if len(args) == 0 {
		display.OutputError(&flags.OutputFormatConfig, "create command requires a region as the first argument.\n\n%s", cmd.UsageString())
		return
	}

	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to get configured cloud project: %s", err)
		return
	}
	region := args[0]

	// Run interactive image & flavor selectors if the flags are set
	interactiveParams, err := GetInstanceFlavorAndImageInteractiveSelector(cmd, args)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to get interactive parameters: %s", err)
		return
	}
	if selected, ok := interactiveParams["targetSpec"].(map[string]any); ok {
		if image, ok := selected["image"]; ok {
			InstanceCreationFlags.ImageID = image.(map[string]any)["id"].(string)
		}
		if flavor, ok := selected["flavor"]; ok {
			InstanceCreationFlags.FlavorID = flavor.(map[string]any)["id"].(string)
		}
	}

	endpoint := instanceV2Endpoint(projectID)
	instance, err := common.CreateResource(
		cmd,
		"/publicCloud/project/{projectId}/compute/instance",
		endpoint,
		CloudInstanceCreationExample,
		instanceCreationSpec(region),
		assets.CloudV2OpenapiSchema,
		// The boot source, an image or a volume with role BOOT, is checked by the API.
		[]string{"targetSpec.name", "targetSpec.flavor.id", "targetSpec.location.region"})
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to create instance: %s", err)
		return
	}

	instanceID, _ := instance["id"].(string)
	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, map[string]any{"id": instanceID}, "⚡️ Instance %s creation started", instanceID)
		return
	}

	log.Printf("⚡️ Instance %s creation started…", instanceID)

	ready, err := waitForCloudResourceReady(fmt.Sprintf("%s/%s", endpoint, url.PathEscape(instanceID)), time.Hour)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for instance creation: %s", err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, ready, "✅ Instance %s created successfully", instanceID)
}

// instanceCreationSpec builds the API v2 creation body from the CLI flags.
// Only the values given on the command line are set, so that they override
// the ones of a parameters file without erasing the others. Lists (networks,
// volumes) are appended to the ones of the file, not replaced.
func instanceCreationSpec(region string) map[string]any {
	f := InstanceCreationFlags
	targetSpec := map[string]any{}

	location := map[string]any{"region": region}
	if f.AvailabilityZone != "" {
		location["availabilityZone"] = f.AvailabilityZone
	}
	targetSpec["location"] = location

	if f.Name != "" {
		targetSpec["name"] = f.Name
	}
	if f.FlavorID != "" {
		targetSpec["flavor"] = map[string]any{"id": f.FlavorID}
	}
	if f.ImageID != "" {
		targetSpec["image"] = map[string]any{"id": f.ImageID}
	}
	if f.BootVolumeID != "" {
		// The instance boots from this volume instead of an image.
		targetSpec["volumes"] = []any{map[string]any{"id": f.BootVolumeID, "role": "BOOT"}}
	}
	if f.GroupID != "" {
		targetSpec["group"] = map[string]any{"id": f.GroupID}
	}
	if f.SSHKeyName != "" {
		targetSpec["sshKeyName"] = f.SSHKeyName
	}
	if f.UserData != "" {
		// API v2 expects the cloud-init payload base64-encoded.
		targetSpec["userData"] = base64.StdEncoding.EncodeToString([]byte(f.UserData))
	}

	var networks []any
	if f.PublicNetwork {
		networks = append(networks, map[string]any{"autoAssignPublicIp": true})
	}
	// The API reads the ip of an entry from its sibling fields: on a private
	// entry it is a fixed address or a floating IP, alone it is a public IP.
	if f.PrivateNetworkID != "" || f.PrivateSubnetID != "" {
		private := map[string]any{}
		if f.PrivateNetworkID != "" {
			private["id"] = f.PrivateNetworkID
		}
		if f.PrivateSubnetID != "" {
			private["subnetId"] = f.PrivateSubnetID
		}
		if f.IP != "" {
			private["ip"] = f.IP
		}
		networks = append(networks, private)
	} else if f.IP != "" {
		networks = append(networks, map[string]any{"ip": f.IP})
	}
	if len(networks) > 0 {
		targetSpec["networks"] = networks
	}

	return map[string]any{"targetSpec": targetSpec}
}

func DeleteInstance(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("%s/%s", instanceV2Endpoint(projectID), url.PathEscape(args[0]))

	if err := httpLib.Client.Delete(endpoint, nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error deleting instance %q: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Instance %s is being deleted", args[0])
}

func GetInstanceFlavorAndImageInteractiveSelector(cmd *cobra.Command, args []string) (map[string]any, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("create command requires a region as the first argument.\nUsage:\n%s", cmd.UsageString())
	}
	region := args[0]

	projectID, err := getConfiguredCloudProject()
	if err != nil {
		return nil, err
	}

	params := map[string]any{}

	// Run interactive image selector if the flag is set
	if InstanceImageViaInteractiveSelector {
		selectedImage, selectedID, err := runImageSelector(projectID, region)
		if err != nil {
			return nil, fmt.Errorf("failed to select an image: %w", err)
		}

		if selectedImage == "" {
			return nil, errors.New("no image selected, exiting")
		}

		params["image"] = map[string]any{
			"id": selectedID,
		}
	}

	// Run interactive flavor selector if the flag is set
	if InstanceFlavorViaInteractiveSelector {
		selectedFlavor, selectedID, err := runFlavorSelector(projectID, region)
		if err != nil {
			return nil, fmt.Errorf("failed to select a flavor: %w", err)
		}

		if selectedFlavor == "" {
			return nil, errors.New("no flavor selected, exiting")
		}

		params["flavor"] = map[string]any{
			"id": selectedID,
		}
	}

	// The values are merged into API v2 creation bodies (parameter file
	// examples), where image and flavor live under targetSpec.
	return map[string]any{"targetSpec": params}, nil
}

// ReinstallInstance rebuilds the instance with an API v2 update of its targetSpec.
func ReinstallInstance(cmd *cobra.Command, args []string) {
	if InstanceReinstallInitFile != "" {
		if err := writeReinstallExample(InstanceReinstallInitFile, InstanceReinstallReplaceInitFile); err != nil {
			display.OutputError(&flags.OutputFormatConfig, "%s", err)
			return
		}
		display.OutputInfo(&flags.OutputFormatConfig, nil, "⚡️ Parameter file written at %s", InstanceReinstallInitFile)
		return
	}

	// No instance ID given, print usage and exit
	if len(args) == 0 {
		cmd.Help()
		display.OutputError(&flags.OutputFormatConfig, "reinstall command requires an instance ID as the first argument.\nUsage:\n%s", cmd.UsageString())
		return
	}
	instanceID := args[0]

	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	imageID := InstanceImageID
	if InstanceImageViaInteractiveSelector {
		log.Print("Flag --image-selector used, the selected image overrides --image")

		region, err := getInstanceRegionV2(projectID, instanceID)
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "%s", err)
			return
		}

		selectedImage, selectedID, err := runImageSelector(projectID, region)
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to select an image: %s", err)
			return
		}
		if selectedImage == "" {
			display.OutputWarning(&flags.OutputFormatConfig, "No image selected, exiting…")
			return
		}

		log.Printf("Selected image %s with ID: %s", selectedImage, selectedID)
		imageID = selectedID
	}

	input, err := readReinstallInput()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	ready, err := reinstallInstanceV2(projectID, instanceID, input, imageID)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error reinstalling instance %q: %s", instanceID, err)
		return
	}

	outputInstanceResult(ready, "⚡️ Instance %s reinstallation started…", "✅ Instance %s reinstalled", instanceID)
}

// writeReinstallExample writes CloudInstanceReinstallExample to path, overwritten only if replace is set.
func writeReinstallExample(path string, replace bool) error {
	if !replace {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("file %q already exists", path)
		}
	}
	if err := os.WriteFile(path, []byte(CloudInstanceReinstallExample), 0o600); err != nil {
		return fmt.Errorf("failed to write parameter file: %w", err)
	}
	return nil
}

// readReinstallInput returns the body given with --from-file, else on stdin, nil if none (an empty pipe is none).
func readReinstallInput() (map[string]any, error) {
	var (
		data   []byte
		source string
		err    error
	)

	switch {
	case flags.ParametersFile != "":
		log.Print("Flag --from-file used, --image overrides the file values")
		source = "file"
		if data, err = os.ReadFile(flags.ParametersFile); err != nil {
			return nil, fmt.Errorf("failed to open given file: %w", err)
		}
	case utils.IsInputFromPipe():
		source = "data"
		if data, err = io.ReadAll(os.Stdin); err != nil {
			return nil, fmt.Errorf("failed to read given data: %w", err)
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return nil, nil
		}
	default:
		return nil, nil
	}

	var input map[string]any
	if err := json.Unmarshal(data, &input); err != nil {
		return nil, fmt.Errorf("failed to parse given %s: %w", source, err)
	}

	return input, nil
}

// reinstallInstanceV2 merges input and imageID over the instance, runs --editor, checks and PUTs the body.
func reinstallInstanceV2(projectID, instanceID string, input map[string]any, imageID string) (map[string]any, error) {
	endpoint := fmt.Sprintf("%s/%s", instanceV2Endpoint(projectID), url.PathEscape(instanceID))

	var instance map[string]any
	if err := httpLib.Client.Get(endpoint, &instance); err != nil {
		return nil, fmt.Errorf("error fetching instance %q: %w", instanceID, err)
	}
	currentImageID := instanceImageID(instance)

	// The PUT is declarative: lists given as input replace the current ones.
	if err := utils.MergeMaps(instance, input, utils.ReplaceSlices); err != nil {
		return nil, fmt.Errorf("failed to merge given parameters: %w", err)
	}

	targetSpec, ok := instance["targetSpec"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("instance %q has no targetSpec", instanceID)
	}
	if imageID != "" {
		targetSpec["image"] = map[string]any{"id": imageID}
	}

	body, err := openapi.FilterEditableFields(
		assets.CloudV2OpenapiSchema,
		"/publicCloud/project/{projectId}/compute/instance/{instanceId}",
		"put",
		instance,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to extract writable properties: %w", err)
	}

	if flags.ParametersViaEditor {
		log.Print("Flag --editor used, --image is already applied to the edited body")

		editable, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("failed to marshal writable body: %w", err)
		}
		edited, err := editor.EditValueWithEditor(editable)
		if err != nil {
			return nil, fmt.Errorf("failed to edit parameters using editor: %w", err)
		}
		body = nil
		if err := json.Unmarshal(edited, &body); err != nil {
			return nil, fmt.Errorf("failed to parse edited parameters: %w", err)
		}
	}

	if err := checkReinstallChanges(instanceID, currentImageID, body); err != nil {
		return nil, err
	}

	if err := httpLib.Client.Put(endpoint, body, nil); err != nil {
		return nil, fmt.Errorf("error updating instance %q: %w", instanceID, err)
	}

	return waitForInstanceIfRequested(endpoint)
}

// instanceImageID returns the current image of the instance, empty when it boots from a volume.
func instanceImageID(instance map[string]any) string {
	for _, key := range []string{"currentState", "targetSpec"} {
		spec, _ := instance[key].(map[string]any)
		image, _ := spec["image"].(map[string]any)
		if id, _ := image["id"].(string); id != "" {
			return id
		}
	}
	return ""
}

// checkReinstallChanges fails when API v2 would not rebuild: same image and no userData.
func checkReinstallChanges(instanceID, currentImageID string, body map[string]any) error {
	targetSpec, _ := body["targetSpec"].(map[string]any)
	if userData, ok := targetSpec["userData"]; ok && userData != nil {
		return nil
	}

	image, _ := targetSpec["image"].(map[string]any)
	imageID, _ := image["id"].(string)
	switch {
	case imageID == "":
		return fmt.Errorf("no image to reinstall instance %s with: give one with --image, --image-selector or targetSpec.image.id", instanceID)
	case imageID == currentImageID:
		return fmt.Errorf("instance %s already runs image %s: API v2 reinstalls only when the image or userData changes", instanceID, imageID)
	}

	return nil
}

func ActivateMonthlyBilling(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/instance/%s/activeMonthlyBilling", projectID, url.PathEscape(args[0]))

	if err := httpLib.Client.Post(endpoint, nil, nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error activating monthly billing for instance %q: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Monthly billing activated for instance %q", args[0])
}

func ListInstanceInterfaces(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/instance/%s/interface", projectID, url.PathEscape(args[0]))

	common.ManageListRequestNoExpand(endpoint, []string{"id", "type", "macAddress", "networkId", "state"}, flags.GenericFilters)
}

func GetInstanceInterface(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/instance/%s/interface", projectID, url.PathEscape(args[0]))

	common.ManageObjectRequest(endpoint, args[1], cloudInstanceInterfaceTemplate)
}

func CreateInstanceInterface(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/instance/%s/interface", projectID, url.PathEscape(args[0]))
	body := map[string]any{
		"networkId": args[1],
	}

	if len(args) > 2 {
		// If a third argument is provided, use it as the IP address
		body["ip"] = args[2]
	}

	if err := httpLib.Client.Post(endpoint, body, nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error creating interface for instance %q: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Interface created successfully")
}

func DeleteInstanceInterface(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/instance/%s/interface/%s", projectID, url.PathEscape(args[0]), url.PathEscape(args[1]))

	if err := httpLib.Client.Delete(endpoint, nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error deleting interface %s for instance %q: %s", args[1], args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Interface deleted successfully")
}

func EnableInstanceInRescueMode(_ *cobra.Command, args []string) {
	var parameters map[string]any
	if InstanceImageID != "" {
		parameters = map[string]any{"imageId": InstanceImageID}
	}

	instanceAction(args, "RESCUE", parameters,
		"⚡️ Instance %s is being rebooted in rescue mode…", "✅ Instance %s is now in rescue mode")
}

func DisableInstanceRescueMode(_ *cobra.Command, args []string) {
	instanceAction(args, "UNRESCUE", nil, "⚡️ Instance %s is exiting rescue mode…", "✅ Instance %s is no longer in rescue mode")
}

func SetInstanceFlavor(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	var flavor string

	if InstanceFlavorViaInteractiveSelector {
		log.Print("Flag --flavor-selector used, all other flags will be ignored")

		region, err := getInstanceRegionV2(projectID, args[0])
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "%s", err)
			return
		}

		// Run interactive flavor selector
		selectedFlavor, selectedID, err := runFlavorSelector(projectID, region)
		if err != nil {
			display.OutputError(&flags.OutputFormatConfig, "failed to run flavor selector: %s", err)
			return
		}

		if selectedFlavor == "" {
			display.OutputWarning(&flags.OutputFormatConfig, "No flavor selected, exiting…")
			return
		}

		flavor = selectedID
	} else if len(args) > 1 {
		flavor = args[1]
	} else {
		display.OutputError(&flags.OutputFormatConfig, "Flavor ID is required when not using the --flavor-selector flag")
		return
	}

	log.Printf("Selected flavor %s", flavor)

	// Changing targetSpec.flavor makes API v2 resize the instance
	ready, err := updateInstanceTargetSpec(projectID, args[0], func(targetSpec map[string]any) error {
		targetSpec["flavor"] = map[string]any{"id": flavor}
		return nil
	})
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error setting flavor for instance %q: %s", args[0], err)
		return
	}

	outputInstanceResult(ready, "⚡️ Instance %s migration to the desired flavor started…", "✅ Instance %s correctly migrated to the desired flavor", args[0])
}

func instanceSnapshotV2Endpoint(projectID string) string {
	return fmt.Sprintf("/v2/publicCloud/project/%s/compute/snapshot", projectID)
}

// getInstanceRegionV2 returns the region of the given instance, read from its
// API v2 targetSpec (currentState is not set while the instance is created).
func getInstanceRegionV2(projectID, instanceID string) (string, error) {
	endpoint := fmt.Sprintf("%s/%s", instanceV2Endpoint(projectID), url.PathEscape(instanceID))
	var instance map[string]any
	if err := httpLib.Client.Get(endpoint, &instance); err != nil {
		return "", fmt.Errorf("failed to fetch instance details: %w", err)
	}
	for _, key := range []string{"targetSpec", "currentState"} {
		spec, _ := instance[key].(map[string]any)
		location, _ := spec["location"].(map[string]any)
		if region, _ := location["region"].(string); region != "" {
			return region, nil
		}
	}
	return "", fmt.Errorf("could not determine the region of instance %q", instanceID)
}

func CreateInstanceSnapshot(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	region, err := getInstanceRegionV2(projectID, args[0])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	// A cross-region snapshot has no API v2 equivalent: it stays on API v1.
	if InstanceSnapshotSpec.DistantRegionName != "" {
		createDistantInstanceSnapshot(projectID, region, args)
		return
	}

	body := map[string]any{
		"targetSpec": map[string]any{
			"name":     args[1],
			"instance": map[string]any{"id": args[0]},
			"location": map[string]any{"region": region},
		},
	}

	var response map[string]any
	if err := httpLib.Client.Post(instanceSnapshotV2Endpoint(projectID), body, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error creating snapshot for instance %q: %s", args[0], err)
		return
	}

	snapshotID, ok := response["id"].(string)
	if !ok || snapshotID == "" {
		display.OutputError(&flags.OutputFormatConfig, "error creating snapshot for instance %q: no ID in the API response: %v", args[0], response)
		return
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, response, "⚡️ Snapshot %s creation started", snapshotID)
		return
	}

	ready, err := waitForCloudResourceReady(fmt.Sprintf("%s/%s", instanceSnapshotV2Endpoint(projectID), url.PathEscape(snapshotID)), 30*time.Minute)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for snapshot %s creation: %s", snapshotID, err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, ready, "✅ Snapshot %s created successfully", snapshotID)
}

// createDistantInstanceSnapshot creates a snapshot copied to another region,
// using API v1 as API v2 has no cross-region snapshot.
func createDistantInstanceSnapshot(projectID, region string, args []string) {
	InstanceSnapshotSpec.SnapshotName = args[1]

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/region/%s/instance/%s/snapshot", projectID, url.PathEscape(region), url.PathEscape(args[0]))
	var response map[string]any
	if err := httpLib.Client.Post(endpoint, InstanceSnapshotSpec, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error creating snapshot for instance %q: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, response, "✅ Snapshot created successfully with ID: %s", response["imageId"])
}

// AbortInstanceSnapshot stays on API v1, as API v2 has no equivalent.
func AbortInstanceSnapshot(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	region, err := getInstanceRegionV2(projectID, args[0])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/region/%s/instance/%s/abortSnapshot", projectID, url.PathEscape(region), url.PathEscape(args[0]))
	if err := httpLib.Client.Post(endpoint, nil, nil); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error aborting snapshot for instance %q: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Snapshot aborted successfully")
}

func ListInstanceSnapshots(_ *cobra.Command, _ []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	common.ManageListRequestNoExpand(instanceSnapshotV2Endpoint(projectID), instanceSnapshotColumnsToDisplay, flags.GenericFilters)
}

func GetInstanceSnapshot(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	common.ManageObjectRequest(instanceSnapshotV2Endpoint(projectID), args[0], "")
}

func DeleteInstanceSnapshot(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("%s/%s", instanceSnapshotV2Endpoint(projectID), url.PathEscape(args[0]))

	// The API answers with the snapshot as it is after the request (DELETING)
	var response map[string]any
	if err := httpLib.Client.Delete(endpoint, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error deleting snapshot %q: %s", args[0], err)
		return
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, response, "⚡️ Snapshot %s deletion started", args[0])
		return
	}

	if err := waitForCloudResourceDeleted(endpoint, 10*time.Minute); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for snapshot %s deletion: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Snapshot %s deleted successfully", args[0])
}

// Application Access

func GetInstanceApplicationAccess(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("/v1/cloud/project/%s/instance/%s/applicationAccess", projectID, url.PathEscape(args[0]))

	var response map[string]any
	if err := httpLib.Client.Post(endpoint, nil, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error getting application access for instance %q: %s", args[0], err)
		return
	}

	display.OutputObject(response, args[0], cloudInstanceApplicationAccessTemplate, &flags.OutputFormatConfig)
}

// Autobackup

func autobackupV2Endpoint(projectID string) string {
	return fmt.Sprintf("/v2/publicCloud/project/%s/compute/autobackup", projectID)
}

// autobackupInstanceID returns the ID of the instance an API v2 autobackup
// belongs to, read from currentState with a fallback on targetSpec.
func autobackupInstanceID(autobackup map[string]any) string {
	for _, key := range []string{"currentState", "targetSpec"} {
		spec, _ := autobackup[key].(map[string]any)
		instance, _ := spec["instance"].(map[string]any)
		if id, _ := instance["id"].(string); id != "" {
			return id
		}
	}
	return ""
}

// getInstanceAutobackup fetches an autobackup and checks it belongs to the given instance.
func getInstanceAutobackup(projectID, instanceID, autobackupID string) (map[string]any, error) {
	endpoint := fmt.Sprintf("%s/%s", autobackupV2Endpoint(projectID), url.PathEscape(autobackupID))
	var autobackup map[string]any
	if err := httpLib.Client.Get(endpoint, &autobackup); err != nil {
		return nil, fmt.Errorf("error fetching autobackup %q: %w", autobackupID, err)
	}
	if owner := autobackupInstanceID(autobackup); owner != instanceID {
		return nil, fmt.Errorf("autobackup %q does not belong to instance %q", autobackupID, instanceID)
	}
	return autobackup, nil
}

func ListAutobackups(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	// The v2 route is not nested under the instance: check the instance exists,
	// so that an unknown ID is an error and not an empty list
	if _, err := getInstanceRegionV2(projectID, args[0]); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	backups, err := httpLib.FetchArray(autobackupV2Endpoint(projectID), "")
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error listing autobackups: %s", err)
		return
	}

	// Keep only the autobackups of the given instance
	filtered := make([]map[string]any, 0)
	for _, b := range backups {
		if backup, ok := b.(map[string]any); ok && autobackupInstanceID(backup) == args[0] {
			filtered = append(filtered, backup)
		}
	}

	filtered, err = filtersLib.FilterLines(filtered, flags.GenericFilters)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to filter results: %s", err)
		return
	}

	display.RenderTable(filtered, autobackupColumnsToDisplay, &flags.OutputFormatConfig)
}

func GetAutobackup(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	autobackup, err := getInstanceAutobackup(projectID, args[0], args[1])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	display.OutputObject(autobackup, args[1], cloudInstanceAutobackupTemplate, &flags.OutputFormatConfig)
}

func CreateAutobackup(cmd *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	// Work on a copy: the flags are bound to the package variable
	spec := AutobackupCreateSpec
	targetSpec := &spec.TargetSpec

	// With a parameters file, an editor or piped parameters, the values may come
	// from there: the flags alone cannot be checked or completed.
	flagsOnly := flags.ParametersFile == "" && !flags.ParametersViaEditor && !utils.IsInputFromPipe()
	if flagsOnly {
		// Fail before any API call, as the required flags of cobra did
		var missing []string
		if targetSpec.Cron == "" {
			missing = append(missing, `"cron"`)
		}
		if targetSpec.Name == "" {
			missing = append(missing, `"name"`)
		}
		if targetSpec.Rotation == 0 {
			missing = append(missing, `"rotation"`)
		}
		if len(missing) > 0 {
			display.OutputError(&flags.OutputFormatConfig, "required flag(s) %s not set (or give the parameters with --from-file or --editor)", strings.Join(missing, ", "))
			return
		}
		if (targetSpec.Distant.Region == "") != (targetSpec.Distant.ImageName == "") {
			display.OutputError(&flags.OutputFormatConfig, "--distant-region and --distant-image-name must be given together")
			return
		}
		// API v1 named the backup images after the workflow: keep this default.
		if targetSpec.ImageName == "" {
			targetSpec.ImageName = targetSpec.Name
		}
	}

	region, err := getInstanceRegionV2(projectID, args[0])
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	// The instance is the command argument and the autobackup lives in its
	// region: both override what a parameters file may contain.
	targetSpec.Instance.ID = args[0]
	targetSpec.Location.Region = region

	response, err := common.CreateResource(
		cmd,
		"/publicCloud/project/{projectId}/compute/autobackup",
		autobackupV2Endpoint(projectID),
		AutobackupCreationExample,
		spec,
		assets.CloudV2OpenapiSchema,
		[]string{"targetSpec.name", "targetSpec.imageName", "targetSpec.cron", "targetSpec.rotation"},
	)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error creating autobackup for instance %q: %s", args[0], err)
		return
	}

	autobackupID, ok := response["id"].(string)
	if !ok || autobackupID == "" {
		display.OutputError(&flags.OutputFormatConfig, "error creating autobackup for instance %q: no ID in the API response: %v", args[0], response)
		return
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, response, "⚡️ Autobackup workflow %s creation started", autobackupID)
		return
	}

	ready, err := waitForCloudResourceReady(fmt.Sprintf("%s/%s", autobackupV2Endpoint(projectID), url.PathEscape(autobackupID)), 10*time.Minute)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for autobackup workflow %s creation: %s", autobackupID, err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, ready, "✅ Autobackup workflow %s created successfully", autobackupID)
}

func DeleteAutobackup(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	// Make sure the autobackup belongs to the given instance before deleting it
	if _, err := getInstanceAutobackup(projectID, args[0], args[1]); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("%s/%s", autobackupV2Endpoint(projectID), url.PathEscape(args[1]))

	// The API answers with the autobackup as it is after the request (DELETING)
	var response map[string]any
	if err := httpLib.Client.Delete(endpoint, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error deleting autobackup %q: %s", args[1], err)
		return
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, response, "⚡️ Autobackup workflow %s deletion started", args[1])
		return
	}

	if err := waitForCloudResourceDeleted(endpoint, 10*time.Minute); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for autobackup workflow %s deletion: %s", args[1], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Autobackup workflow %s deleted successfully", args[1])
}

// Instance Groups

func instanceGroupV2Endpoint(projectID string) string {
	return fmt.Sprintf("/v2/publicCloud/project/%s/compute/instanceGroup", projectID)
}

func ListInstanceGroups(_ *cobra.Command, _ []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	body, err := httpLib.FetchArray(instanceGroupV2Endpoint(projectID), "")
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to fetch instance groups: %s", err)
		return
	}

	groups := make([]map[string]any, 0, len(body))
	for _, object := range body {
		if group, ok := object.(map[string]any); ok {
			groups = append(groups, group)
		}
	}

	// Filter on the raw API v2 objects, so that --filter behaves the same in
	// every output format (e.g. on currentState.members).
	groups, err = filtersLib.FilterLines(groups, flags.GenericFilters)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to filter results: %s", err)
		return
	}

	// For the plain table only, add the number of members to each group, as v1
	// listed the instance IDs. Every other output (json, yaml, a custom
	// expression, interactive) gets the raw API v2 object, like get does.
	// currentState is null while a group is CREATING: no member yet.
	if flags.OutputFormatConfig.Output == "" {
		for _, group := range groups {
			members := 0
			if state, ok := group["currentState"].(map[string]any); ok {
				if list, ok := state["members"].([]any); ok {
					members = len(list)
				}
			}
			group["members"] = members
		}
	}

	display.RenderTable(groups, instanceGroupColumnsToDisplay, &flags.OutputFormatConfig)
}

func GetInstanceGroup(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	common.ManageObjectRequest(instanceGroupV2Endpoint(projectID), args[0], cloudInstanceGroupTemplate)
}

// instanceGroupPolicy converts the --type flag value (affinity, anti-affinity)
// to the API v2 placement policy (AFFINITY, ANTI_AFFINITY). Only the two
// documented spellings are accepted, as in v1.
func instanceGroupPolicy(groupType string) (string, error) {
	switch groupType {
	case "affinity":
		return "AFFINITY", nil
	case "anti-affinity":
		return "ANTI_AFFINITY", nil
	}
	return "", fmt.Errorf("invalid group type: %q. Use 'affinity' or 'anti-affinity'", groupType)
}

func CreateInstanceGroup(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	policy, err := instanceGroupPolicy(InstanceGroupType)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	body := map[string]any{
		"targetSpec": map[string]any{
			"name":     args[0],
			"location": map[string]any{"region": args[1]},
			"policy":   policy,
		},
	}

	var response map[string]any
	if err := httpLib.Client.Post(instanceGroupV2Endpoint(projectID), body, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error creating instance group: %s", err)
		return
	}

	groupID, ok := response["id"].(string)
	if !ok || groupID == "" {
		display.OutputError(&flags.OutputFormatConfig, "error creating instance group: no ID in the API response: %v", response)
		return
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, response, "⚡️ Instance group %s creation started", groupID)
		return
	}

	ready, err := waitForCloudResourceReady(fmt.Sprintf("%s/%s", instanceGroupV2Endpoint(projectID), url.PathEscape(groupID)), 10*time.Minute)
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for instance group %s creation: %s", groupID, err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, ready, "✅ Instance group %s created successfully", groupID)
}

func DeleteInstanceGroup(_ *cobra.Command, args []string) {
	projectID, err := getConfiguredCloudProject()
	if err != nil {
		display.OutputError(&flags.OutputFormatConfig, "%s", err)
		return
	}

	endpoint := fmt.Sprintf("%s/%s", instanceGroupV2Endpoint(projectID), url.PathEscape(args[0]))

	// The API answers with the group as it is after the request (DELETING)
	var response map[string]any
	if err := httpLib.Client.Delete(endpoint, &response); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "error deleting instance group %q: %s", args[0], err)
		return
	}

	if !flags.WaitForTask {
		display.OutputInfo(&flags.OutputFormatConfig, response, "⚡️ Instance group %s deletion started", args[0])
		return
	}

	if err := waitForCloudResourceDeleted(endpoint, 10*time.Minute); err != nil {
		display.OutputError(&flags.OutputFormatConfig, "failed to wait for instance group %s deletion: %s", args[0], err)
		return
	}

	display.OutputInfo(&flags.OutputFormatConfig, nil, "✅ Instance group %s deleted successfully", args[0])
}
