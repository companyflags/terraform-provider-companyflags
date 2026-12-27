package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// tenant levels is the organization's one chain of tenant levels, top to bottom: one resource, as the API saves it whole.
type tenantLevels struct{ base }

func newTenantLevels() resource.Resource { return &tenantLevels{} }

type tenantLevelModel struct {
	Key      types.String `tfsdk:"key"`
	Singular types.String `tfsdk:"singular"`
	Plural   types.String `tfsdk:"plural"`
}

type tenantLevelsModel struct {
	ID           types.String       `tfsdk:"id"`
	TenantLevels []tenantLevelModel `tfsdk:"tenant_levels"`
}

type tenantLevelJSON struct {
	Key      string `json:"key"`
	Singular string `json:"singular"`
	Plural   string `json:"plural"`
}

func (r *tenantLevels) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant_levels"
}

func (r *tenantLevels) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The tenant levels of the organization, top to bottom, such as company then brand. Use it once per organization. " +
			"A level that has tenants can't be removed. Destroying this resource keeps the levels.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "Always tenant_levels.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"tenant_levels": schema.ListNestedAttribute{Required: true, Description: "The levels, top to bottom.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"key":      schema.StringAttribute{Required: true, Description: "Its key, such as company."},
					"singular": schema.StringAttribute{Required: true, Description: "One of them, in words: company."},
					"plural":   schema.StringAttribute{Required: true, Description: "Several: companies."},
				}}},
		},
	}
}

func (r *tenantLevels) save(ctx context.Context, list []tenantLevelModel) (tenantLevelsModel, error) {
	body := struct {
		TenantLevels []tenantLevelJSON `json:"tenantLevels"`
	}{TenantLevels: []tenantLevelJSON{}}
	for _, d := range list {
		body.TenantLevels = append(body.TenantLevels, tenantLevelJSON{Key: d.Key.ValueString(), Singular: d.Singular.ValueString(), Plural: d.Plural.ValueString()})
	}
	if err := r.client.Do(ctx, "PUT", "/tenant-levels", body, nil); err != nil {
		return tenantLevelsModel{}, err
	}
	return r.read(ctx)
}

func (r *tenantLevels) read(ctx context.Context) (tenantLevelsModel, error) {
	var got struct {
		TenantLevels []tenantLevelJSON `json:"tenantLevels"`
	}
	if err := r.client.Do(ctx, "GET", "/tenant-levels", nil, &got); err != nil {
		return tenantLevelsModel{}, err
	}
	m := tenantLevelsModel{ID: types.StringValue("tenant_levels"), TenantLevels: []tenantLevelModel{}}
	for _, d := range got.TenantLevels {
		m.TenantLevels = append(m.TenantLevels, tenantLevelModel{Key: types.StringValue(d.Key), Singular: types.StringValue(d.Singular), Plural: types.StringValue(d.Plural)})
	}
	return m, nil
}

func (r *tenantLevels) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tenantLevelsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.save(ctx, plan.TenantLevels)
	if err != nil {
		failed(&resp.Diagnostics, "save the tenant levels", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenantLevels) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	now, err := r.read(ctx)
	if err != nil {
		failed(&resp.Diagnostics, "read the tenant levels", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *tenantLevels) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tenantLevelsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.save(ctx, plan.TenantLevels)
	if err != nil {
		failed(&resp.Diagnostics, "save the tenant levels", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

// Delete keeps the chain: flags' rules and every tenant hang on it, and the API refuses removing one with tenants.
func (r *tenantLevels) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("The tenant levels are kept", "Terraform no longer manages them, and they stay in CompanyFlags.")
}

func (r *tenantLevels) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	now, err := r.read(ctx)
	if err != nil {
		failed(&resp.Diagnostics, "read the tenant levels", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
