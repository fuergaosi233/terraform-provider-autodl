package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fuergaosi233/terraform-provider-autodl/internal/autodl"
)

type proInstanceResource struct{ client *configuredClient }

type proInstanceModel struct {
	DataCenters       types.List   `tfsdk:"data_centers"`
	GPUCount          types.Int64  `tfsdk:"gpu_count"`
	SystemDiskExtraGB types.Int64  `tfsdk:"system_disk_extra_gb"`
	GPUSpecUUID       types.String `tfsdk:"gpu_spec_uuid"`
	ImageUUID         types.String `tfsdk:"image_uuid"`
	CUDAVersionMin    types.Int64  `tfsdk:"cuda_version_min"`
	Name              types.String `tfsdk:"name"`
	StartCommand      types.String `tfsdk:"start_command"`
	DesiredState      types.String `tfsdk:"desired_state"`
	MaxPaygPrice      types.Int64  `tfsdk:"max_payg_price"`
	InstanceID        types.String `tfsdk:"instance_id"`
	Status            types.String `tfsdk:"status"`
	SSHHost           types.String `tfsdk:"ssh_host"`
	SSHPort           types.Int64  `tfsdk:"ssh_port"`
	PaygPrice         types.Int64  `tfsdk:"payg_price"`
	Service6006Domain types.String `tfsdk:"service_6006_domain"`
	Service6008Domain types.String `tfsdk:"service_6008_domain"`
}

func NewProInstanceResource() resource.Resource { return &proInstanceResource{} }

func (r *proInstanceResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_pro_instance"
}

func (r *proInstanceResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	response.Schema = schema.Schema{
		Description: "An AutoDL Pro pay-as-you-go GPU instance.",
		Attributes: map[string]schema.Attribute{
			"data_centers": schema.ListAttribute{
				Optional: true, ElementType: types.StringType,
				Description:   "Ordered acceptable data centers. Known values: westDC3 (西北), beijingDC2 (北京). Empty lets AutoDL choose.",
				Validators:    []validator.List{listvalidator.ValueStringsAre(stringvalidator.OneOf("westDC3", "beijingDC2"))},
				PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
			},
			"gpu_count": schema.Int64Attribute{
				Required: true, Description: "Requested GPU count (1-4).",
				Validators:    []validator.Int64{int64validator.Between(1, 4)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"system_disk_extra_gb": schema.Int64Attribute{
				Optional: true, Computed: true, Description: "Additional system disk in GiB (default 0, maximum 500).",
				Validators:    []validator.Int64{int64validator.Between(0, 500)},
				Default:       int64default.StaticInt64(0),
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"gpu_spec_uuid": schema.StringAttribute{
				Required: true, Description: "AutoDL GPU specification UUID, for example pro6000-p.", PlanModifiers: replace,
			},
			"image_uuid": schema.StringAttribute{
				Required: true, Description: "Public or private AutoDL image UUID.", PlanModifiers: replace,
			},
			"cuda_version_min": schema.Int64Attribute{
				Required: true, Description: "Minimum host CUDA driver encoding; 128 means CUDA >= 12.8.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Optional: true, Description: "Instance display name.", PlanModifiers: replace,
			},
			"start_command": schema.StringAttribute{
				Optional: true, Description: "Command AutoDL runs after create/power-on. Its exit status does not affect instance state.", PlanModifiers: replace,
			},
			"desired_state": schema.StringAttribute{
				Optional: true, Computed: true, Description: "Desired power state: running or stopped (default running).",
				Validators: []validator.String{stringvalidator.OneOf("running", "stopped")},
				Default:    stringdefault.StaticString("running"),
			},
			"max_payg_price": schema.Int64Attribute{
				Optional: true, Description: "Optional create-time ceiling in the raw payg_price units returned by AutoDL. If exceeded, the new instance is stopped and released.",
				Validators: []validator.Int64{int64validator.AtLeast(0)},
			},
			"instance_id":         schema.StringAttribute{Computed: true, Description: "AutoDL instance UUID."},
			"status":              schema.StringAttribute{Computed: true, Description: "Current AutoDL instance status."},
			"ssh_host":            schema.StringAttribute{Computed: true, Description: "Non-secret SSH proxy hostname."},
			"ssh_port":            schema.Int64Attribute{Computed: true, Description: "Non-secret SSH proxy port."},
			"payg_price":          schema.Int64Attribute{Computed: true, Description: "Current discounted price in AutoDL's raw API units."},
			"service_6006_domain": schema.StringAttribute{Computed: true, Description: "Public AutoDL custom-service endpoint mapped to container port 6006."},
			"service_6008_domain": schema.StringAttribute{Computed: true, Description: "Public AutoDL custom-service endpoint mapped to container port 6008."},
		},
	}

}

func (r *proInstanceResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	client, ok := request.ProviderData.(*configuredClient)
	if !ok {
		response.Diagnostics.Append(unexpectedClientDiagnostic(request.ProviderData))
		return
	}
	r.client = client
}

func (r *proInstanceResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan proInstanceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	dataCenters := make([]string, 0)
	if !plan.DataCenters.IsNull() && !plan.DataCenters.IsUnknown() {
		response.Diagnostics.Append(plan.DataCenters.ElementsAs(ctx, &dataCenters, false)...)
	}
	if response.Diagnostics.HasError() {
		return
	}

	id, err := r.client.API.Create(ctx, autodl.CreateRequest{
		DataCenterList:     dataCenters,
		GPUAmount:          plan.GPUCount.ValueInt64(),
		ExpandSystemDiskGB: int64Value(plan.SystemDiskExtraGB, 0),
		GPUSpecUUID:        plan.GPUSpecUUID.ValueString(),
		ImageUUID:          plan.ImageUUID.ValueString(),
		CUDAVersionFrom:    plan.CUDAVersionMin.ValueInt64(),
		InstanceName:       stringValue(plan.Name, ""),
		StartCommand:       stringValue(plan.StartCommand, ""),
	})
	if err != nil {
		response.Diagnostics.AddError("Unable to create AutoDL Pro instance", err.Error())
		return
	}
	plan.InstanceID = types.StringValue(id)
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	opCtx, cancel := context.WithTimeout(ctx, r.client.OperationTimeout)
	defer cancel()
	if err := r.waitForState(opCtx, id, "running"); err != nil {
		response.Diagnostics.AddError("AutoDL instance did not become running", err.Error())
		return
	}
	snapshot, err := r.client.API.Snapshot(opCtx, id)
	if err != nil {
		response.Diagnostics.AddError("Unable to read new AutoDL instance", err.Error())
		return
	}
	if !plan.MaxPaygPrice.IsNull() && snapshot.PaygPrice > plan.MaxPaygPrice.ValueInt64() {
		cleanupErr := r.stopAndRelease(opCtx, id)
		message := fmt.Sprintf("created instance price %d exceeds max_payg_price %d", snapshot.PaygPrice, plan.MaxPaygPrice.ValueInt64())
		if cleanupErr != nil {
			message += "; automatic cleanup failed and the instance ID remains in state so destroy can be retried: " + cleanupErr.Error()
			plan.Status = types.StringValue("price_guard_cleanup_failed")
			plan.SSHHost = types.StringValue(snapshot.ProxyHost)
			plan.SSHPort = types.Int64Value(snapshot.SSHPort)
			plan.PaygPrice = types.Int64Value(snapshot.PaygPrice)
			plan.Service6006Domain = types.StringValue(snapshot.Service6006Domain)
			plan.Service6008Domain = types.StringValue(snapshot.Service6008Domain)
			response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
		} else {
			message += "; the instance was stopped and released"
			response.State.RemoveResource(ctx)
		}
		response.Diagnostics.AddError("AutoDL price ceiling exceeded", message)
		return
	}

	desired := stringValue(plan.DesiredState, "running")
	if desired == "stopped" {
		if err := r.setPowerState(opCtx, id, "stopped", ""); err != nil {
			response.Diagnostics.AddError("Unable to stop new AutoDL instance", err.Error())
			return
		}
	}
	if !r.readIntoState(ctx, &plan, &response.Diagnostics) && !response.Diagnostics.HasError() {
		response.Diagnostics.AddError("New AutoDL instance disappeared", "The instance no longer exists after creation.")
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *proInstanceResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state proInstanceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	if !r.readIntoState(ctx, &state, &response.Diagnostics) {
		if !response.Diagnostics.HasError() {
			response.State.RemoveResource(ctx)
		}
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *proInstanceResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan proInstanceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	id := plan.InstanceID.ValueString()
	desired := stringValue(plan.DesiredState, "running")
	status, err := r.client.API.Status(ctx, id)
	if err != nil {
		response.Diagnostics.AddError("Unable to read AutoDL instance status", err.Error())
		return
	}
	if releasedStatus(status) {
		response.Diagnostics.AddError("AutoDL instance was already released", "Remove the released instance from Terraform state and create a replacement.")
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, r.client.OperationTimeout)
	defer cancel()
	if !statusMatches(status, desired) {
		if err := r.setPowerState(opCtx, id, desired, stringValue(plan.StartCommand, "")); err != nil {
			response.Diagnostics.AddError("Unable to change AutoDL power state", err.Error())
			return
		}
	}
	if !r.readIntoState(ctx, &plan, &response.Diagnostics) && !response.Diagnostics.HasError() {
		response.Diagnostics.AddError("AutoDL instance disappeared", "The instance no longer exists after the power-state change.")
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *proInstanceResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state proInstanceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, r.client.OperationTimeout)
	defer cancel()
	if err := r.stopAndRelease(opCtx, state.InstanceID.ValueString()); err != nil {
		response.Diagnostics.AddError("Unable to release AutoDL Pro instance", err.Error())
	}
}

func (r *proInstanceResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("instance_id"), request, response)
}

func (r *proInstanceResource) readIntoState(ctx context.Context, state *proInstanceModel, diagnostics *diag.Diagnostics) bool {
	id := state.InstanceID.ValueString()
	status, err := r.client.API.Status(ctx, id)
	if err != nil {
		if autodl.IsNotFound(err) {
			return false
		}
		diagnostics.AddError("Unable to read AutoDL instance status", err.Error())
		return false
	}
	if releasedStatus(status) {
		return false
	}
	snapshot, err := r.client.API.Snapshot(ctx, id)
	if err != nil {
		diagnostics.AddError("Unable to read AutoDL instance snapshot", err.Error())
		return false
	}
	state.Status = types.StringValue(status)
	state.SSHHost = types.StringValue(snapshot.ProxyHost)
	state.SSHPort = types.Int64Value(snapshot.SSHPort)
	state.PaygPrice = types.Int64Value(snapshot.PaygPrice)
	state.Service6006Domain = types.StringValue(snapshot.Service6006Domain)
	state.Service6008Domain = types.StringValue(snapshot.Service6008Domain)
	return true
}

func (r *proInstanceResource) stopAndRelease(ctx context.Context, id string) error {
	status, err := r.client.API.Status(ctx, id)
	if autodl.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if releasedStatus(status) {
		return nil
	}
	if !statusMatches(status, "stopped") {
		if err := r.setPowerState(ctx, id, "stopped", ""); err != nil {
			return err
		}
	}
	if err := r.client.API.Release(ctx, id); err != nil && !autodl.IsNotFound(err) {
		status, statusErr := r.client.API.Status(ctx, id)
		if statusErr == nil && !releasedStatus(status) {
			return err
		}
		if statusErr != nil && !autodl.IsNotFound(statusErr) {
			return fmt.Errorf("release failed: %v; status confirmation failed: %w", err, statusErr)
		}
	}
	return r.waitForMissing(ctx, id)
}

func (r *proInstanceResource) setPowerState(ctx context.Context, id, desired, startCommand string) error {
	var actionErr error
	if desired == "running" {
		actionErr = r.client.API.PowerOn(ctx, id, startCommand)
	} else {
		actionErr = r.client.API.PowerOff(ctx, id)
	}
	if actionErr != nil {
		status, statusErr := r.client.API.Status(ctx, id)
		if statusErr != nil || !statusMatches(status, desired) {
			return actionErr
		}
		return nil
	}
	return r.waitForState(ctx, id, desired)
}

func (r *proInstanceResource) waitForState(ctx context.Context, id, target string) error {
	ticker := time.NewTicker(r.client.PollInterval)
	defer ticker.Stop()
	for {
		status, err := r.client.API.Status(ctx, id)
		if err != nil {
			return err
		}
		if statusMatches(status, target) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for %s: last status %q: %w", target, status, ctx.Err())
		case <-ticker.C:
		}
	}
}

func (r *proInstanceResource) waitForMissing(ctx context.Context, id string) error {
	ticker := time.NewTicker(r.client.PollInterval)
	defer ticker.Stop()
	for {
		status, err := r.client.API.Status(ctx, id)
		if autodl.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if releasedStatus(status) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for release: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func statusMatches(actual, desired string) bool {
	return strings.EqualFold(strings.TrimSpace(actual), desired)
}

func releasedStatus(status string) bool {
	normalized := strings.ToLower(strings.TrimSpace(status))
	return normalized == "released" || normalized == "deleted"
}

var (
	_ resource.Resource                = (*proInstanceResource)(nil)
	_ resource.ResourceWithConfigure   = (*proInstanceResource)(nil)
	_ resource.ResourceWithImportState = (*proInstanceResource)(nil)
)
