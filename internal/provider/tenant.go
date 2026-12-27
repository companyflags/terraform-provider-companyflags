package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tenant struct{ base }

func newTenant() resource.Resource { return &tenant{} }

type tenantModel struct {
	TenantLevel types.String         `tfsdk:"tenant_level"`
	Key         types.String         `tfsdk:"key"`
	Name        types.String         `tfsdk:"name"`
	Parent      types.String         `tfsdk:"parent"`
	Attributes  jsontypes.Normalized `tfsdk:"attributes"`
}

type tenantJSON struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	Parent     *string         `json:"parent"`
	Attributes json.RawMessage `json:"attributes"`
}

func (r *tenant) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant"
}

func (r *tenant) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A tenant of a tenant level, such as the company Acme. It is in every environment.",
		Attributes: map[string]schema.Attribute{
			"tenant_level": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Its tenant level's key."},
			"key": schema.StringAttribute{Required: true, PlanModifiers: replace,
				Description: "Its key: letters, digits, dashes and underscores, such as acme. Capitals matter. It can't change."},
			"name":   schema.StringAttribute{Required: true, Description: "Its name, such as Acme Corp."},
			"parent": schema.StringAttribute{Optional: true, Description: "The key of the tenant above it, in the tenant level above."},
			"attributes": schema.StringAttribute{Optional: true, CustomType: jsontypes.NormalizedType{},
				Description: "Its own values of attributes as JSON, for rules to use: jsonencode({ plan = \"team\" }). Left out: none."},
		},
	}
}

func (r *tenant) read(ctx context.Context, tenantLevel, key string) (tenantModel, error) {
	var e tenantJSON
	err := r.client.Do(ctx, "GET", PathOf("tenant-levels", tenantLevel, "tenants", key), nil, &e)
	attributes := jsontypes.NewNormalizedNull()
	if len(e.Attributes) > 0 && string(e.Attributes) != "null" {
		attributes = jsontypes.NewNormalizedValue(string(e.Attributes))
	}
	return tenantModel{TenantLevel: types.StringValue(tenantLevel), Key: types.StringValue(e.Key), Name: types.StringValue(e.Name), Parent: optional(e.Parent), Attributes: attributes}, err
}

func (r *tenant) put(ctx context.Context, plan tenantModel) (tenantModel, error) {
	body := map[string]any{"name": plan.Name.ValueString(), "parent": str(plan.Parent), "attributes": nil}
	if !plan.Attributes.IsNull() {
		body["attributes"] = json.RawMessage(plan.Attributes.ValueString())
	}
	if err := r.client.Do(ctx, "PUT", PathOf("tenant-levels", plan.TenantLevel.ValueString(), "tenants", plan.Key.ValueString()), body, nil); err != nil {
		return plan, err
	}
	return r.read(ctx, plan.TenantLevel.ValueString(), plan.Key.ValueString())
}

func (r *tenant) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tenantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.put(ctx, plan)
	if err != nil {
		failed(&resp.Diagnostics, "add the tenant", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenant) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tenantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.read(ctx, state.TenantLevel.ValueString(), state.Key.ValueString())
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the tenant", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenant) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tenantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.put(ctx, plan)
	if err != nil {
		failed(&resp.Diagnostics, "change the tenant", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenant) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tenantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, "DELETE", PathOf("tenant-levels", state.TenantLevel.ValueString(), "tenants", state.Key.ValueString()), map[string]any{}, nil)
	if err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "remove the tenant", err)
	}
}

// ImportState takes <tenant level>/<key>, such as company/acme.
func (r *tenant) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tenantLevel, key, ok := strings.Cut(req.ID, "/")
	if !ok {
		resp.Diagnostics.AddError("Import as <tenant level>/<key>", fmt.Sprintf("such as company/acme, not %q", req.ID))
		return
	}
	now, err := r.read(ctx, tenantLevel, key)
	if err != nil {
		failed(&resp.Diagnostics, "read the tenant", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
