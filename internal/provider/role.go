package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// role is one of the organization's own roles. Who has it stays in the console: people and groups are a person's to give.
type role struct{ base }

func newRole() resource.Resource { return &role{} }

type roleModel struct {
	Key          types.String `tfsdk:"key"`
	Label        types.String `tfsdk:"label"`
	Description  types.String `tfsdk:"description"`
	Changes      types.Bool   `tfsdk:"changes"`
	Reviews      types.Bool   `tfsdk:"reviews"`
	BreaksGlass  types.Bool   `tfsdk:"breaks_glass"`
	PausesGroups types.Bool   `tfsdk:"pauses_groups"`
	Reason       types.String `tfsdk:"reason"`
}

type roleJSON struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	Changes      bool   `json:"changes"`
	Reviews      bool   `json:"reviews"`
	BreaksGlass  bool   `json:"breaksGlass"`
	PausesGroups bool   `json:"pausesGroups"`
}

func (r *role) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role"
}

func (r *role) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A role of the organization's own. Its abilities each need the one before: changes, reviews, breaks_glass.",
		Attributes: map[string]schema.Attribute{
			"key": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description: "Its key, such as releaser. It can't change."},
			"label":         schema.StringAttribute{Required: true, Description: "Its name, as people see it."},
			"description":   schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(""), Description: "What it is for, as people see it."},
			"changes":       schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Changes flags."},
			"reviews":       schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Approves others' requests."},
			"breaks_glass":  schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Turns a flag off without review."},
			"pauses_groups": schema.BoolAttribute{Optional: true, Computed: true, Description: "Pauses and resumes groups of flags. A role that changes flags always can."},
			"reason":        schema.StringAttribute{Optional: true, Description: "Why. Needed when a role that exists gets more abilities. Not read back."},
		},
	}
}

// ValidateConfig refuses what the server would answer otherwise: a role that changes flags always pauses groups.
func (r *role) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m roleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if m.Changes.ValueBool() && !m.PausesGroups.IsNull() && !m.PausesGroups.IsUnknown() && !m.PausesGroups.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("pauses_groups"), "A role that changes flags can pause groups", "Leave pauses_groups out.")
	}
}

func (r *role) read(ctx context.Context, key string, was roleModel) (roleModel, error) {
	var j roleJSON
	if err := r.client.Do(ctx, "GET", PathOf("roles", key), nil, &j); err != nil {
		return was, err
	}
	return roleModel{Key: types.StringValue(j.Key), Label: types.StringValue(j.Label), Description: types.StringValue(j.Description),
		Changes: types.BoolValue(j.Changes), Reviews: types.BoolValue(j.Reviews), BreaksGlass: types.BoolValue(j.BreaksGlass),
		PausesGroups: types.BoolValue(j.PausesGroups), Reason: was.Reason}, nil
}

// body is the role as the API takes it: its key goes with a new one, and a reason with a change.
func (m roleModel) body() map[string]any {
	b := map[string]any{"label": m.Label.ValueString(), "description": m.Description.ValueString(),
		"changes": m.Changes.ValueBool(), "reviews": m.Reviews.ValueBool(), "breaksGlass": m.BreaksGlass.ValueBool()}
	if !m.PausesGroups.IsUnknown() {
		b["pausesGroups"] = m.PausesGroups.ValueBool()
	}
	return b
}

func (r *role) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan roleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := plan.body()
	body["key"] = plan.Key.ValueString()
	if err := r.client.Do(ctx, "POST", "/roles", body, nil); err != nil {
		failed(&resp.Diagnostics, "add the role", err)
		return
	}
	now, err := r.read(ctx, plan.Key.ValueString(), plan)
	if err != nil {
		failed(&resp.Diagnostics, "read the role", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *role) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state roleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.read(ctx, state.Key.ValueString(), state)
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the role", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *role) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan roleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	b := plan.body()
	if s := str(plan.Reason); s != nil {
		b["reason"] = *s
	}
	if err := r.client.Do(ctx, "PUT", PathOf("roles", plan.Key.ValueString()), b, nil); err != nil {
		failed(&resp.Diagnostics, "change the role", err)
		return
	}
	now, err := r.read(ctx, plan.Key.ValueString(), plan)
	if err != nil {
		failed(&resp.Diagnostics, "read the role", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *role) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state roleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Do(ctx, "DELETE", PathOf("roles", state.Key.ValueString()), nil, nil); err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "remove the role", err)
	}
}

func (r *role) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("key"), req, resp)
}
