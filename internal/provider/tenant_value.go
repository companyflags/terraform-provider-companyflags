package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tenantValue struct{ base }

func newTenantValue() resource.Resource { return &tenantValue{} }

type tenantValueModel struct {
	Project     types.String         `tfsdk:"project"`
	Environment types.String         `tfsdk:"environment"`
	Flag        types.String         `tfsdk:"flag"`
	Tenant      types.String         `tfsdk:"tenant"`
	Value       jsontypes.Normalized `tfsdk:"value"`
	Reason      types.String         `tfsdk:"reason"`
}

func (m tenantValueModel) path() string {
	return InProject(m.Project.ValueString(), "environments", m.Environment.ValueString(), "flags", m.Flag.ValueString(), "tenants", m.Tenant.ValueString())
}

func (r *tenantValue) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant_value"
}

func (r *tenantValue) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A tenant's own value of a flag in one environment, such as a customer's limit. Its own rules stay in the console.",
		Attributes: map[string]schema.Attribute{
			"project":     schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The project's key."},
			"environment": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The environment's key."},
			"flag":        schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The flag's key."},
			"tenant":      schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The tenant's key."},
			"value": schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{},
				Description: "The value itself as JSON, not a variant's key: jsonencode(500), jsonencode(true)."},
			"reason": schema.StringAttribute{Optional: true, Description: "Why, for History and for whoever reviews it."},
		},
	}
}

// read is the value there is now; without one of its own (its rules alone, or nothing), a 404.
func (r *tenantValue) read(ctx context.Context, m tenantValueModel) (tenantValueModel, error) {
	var now struct {
		Value json.RawMessage `json:"value"`
	}
	if err := r.client.Do(ctx, "GET", m.path(), nil, &now); err != nil {
		return m, err
	}
	if len(now.Value) == 0 || string(now.Value) == "null" {
		return m, &APIError{Status: 404, Code: "not_found", Message: "it has rules of its own there, and no value"}
	}
	m.Value = jsontypes.NewNormalizedValue(string(now.Value))
	return m, nil
}

func (r *tenantValue) put(ctx context.Context, plan tenantValueModel) (tenantValueModel, error) {
	body := map[string]any{"value": json.RawMessage(plan.Value.ValueString())}
	if s := str(plan.Reason); s != nil {
		body["reason"] = *s
	}
	if err := r.client.Do(ctx, "PUT", plan.path(), body, nil); err != nil {
		return plan, err
	}
	return r.read(ctx, plan)
}

func (r *tenantValue) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tenantValueModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.put(ctx, plan)
	if err != nil {
		failed(&resp.Diagnostics, "set the tenant's value", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenantValue) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tenantValueModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.read(ctx, state)
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the tenant's value", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenantValue) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tenantValueModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.put(ctx, plan)
	if err != nil {
		failed(&resp.Diagnostics, "change the tenant's value", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenantValue) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tenantValueModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Do(ctx, "DELETE", state.path(), map[string]any{}, nil); err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "remove the tenant's value", err)
	}
}

// ImportState takes <project>/<environment>/<flag>/<tenant>, such as web/prod/seats/acme.
func (r *tenantValue) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := importParts(&resp.Diagnostics, req.ID, 4, "<project>/<environment>/<flag>/<tenant>", "web/prod/seats/acme")
	if !ok {
		return
	}
	now, err := r.read(ctx, tenantValueModel{Project: types.StringValue(parts[0]), Environment: types.StringValue(parts[1]),
		Flag: types.StringValue(parts[2]), Tenant: types.StringValue(parts[3]), Reason: types.StringNull()})
	if err != nil {
		failed(&resp.Diagnostics, "read the tenant's value", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
