package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type environment struct{ base }

func newEnvironment() resource.Resource { return &environment{} }

type environmentModel struct {
	Project   types.String `tfsdk:"project"`
	Key       types.String `tfsdk:"key"`
	Name      types.String `tfsdk:"name"`
	Approvals types.Int64  `tfsdk:"approvals"`
}

type environmentJSON struct {
	Key       string  `json:"key"`
	Name      *string `json:"name,omitempty"`
	Approvals *int64  `json:"approvals,omitempty"`
}

func (r *environment) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (r *environment) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An environment of a project. Every flag of the project is in it, off, until its settings there are published. " +
			"Destroying it deletes its flags' settings and API keys, so apps that read it get the defaults in their code. " +
			"It is refused while changes there need approval, or while it is the only one of a project that has flags.",
		Attributes: map[string]schema.Attribute{
			"project": projectAttribute(),
			"key": schema.StringAttribute{Required: true, Description: "Its key, such as staging. It can't change.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"name": schema.StringAttribute{Optional: true, Computed: true, Description: "Its name.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"approvals": schema.Int64Attribute{Optional: true, Computed: true,
				Description:   "How many approvals a change there needs. Lowering it is done in the console, by a signed-in admin.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
		},
	}
}

func (r *environment) read(ctx context.Context, project, key string) (environmentModel, error) {
	var e environmentJSON
	err := r.client.Do(ctx, "GET", InProject(project, "environments", key), nil, &e)
	return environmentModel{Project: types.StringValue(project), Key: types.StringValue(e.Key), Name: optional(e.Name),
		Approvals: types.Int64PointerValue(e.Approvals)}, err
}

func (r *environment) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := environmentJSON{Key: plan.Key.ValueString(), Name: str(plan.Name), Approvals: plan.Approvals.ValueInt64Pointer()}
	if err := r.client.Do(ctx, "POST", InProject(plan.Project.ValueString(), "environments"), body, nil); err != nil {
		failed(&resp.Diagnostics, "make the environment", err)
		return
	}
	now, err := r.read(ctx, plan.Project.ValueString(), plan.Key.ValueString())
	if err != nil {
		failed(&resp.Diagnostics, "read the environment", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *environment) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state environmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.read(ctx, state.Project.ValueString(), state.Key.ValueString())
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the environment", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *environment) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{}
	if s := str(plan.Name); s != nil {
		body["name"] = *s
	}
	if !plan.Approvals.IsNull() && !plan.Approvals.IsUnknown() {
		body["approvals"] = plan.Approvals.ValueInt64()
	}
	if err := r.client.Do(ctx, "PATCH", InProject(plan.Project.ValueString(), "environments", plan.Key.ValueString()), body, nil); err != nil {
		failed(&resp.Diagnostics, "change the environment", err)
		return
	}
	now, err := r.read(ctx, plan.Project.ValueString(), plan.Key.ValueString())
	if err != nil {
		failed(&resp.Diagnostics, "read the environment", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *environment) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state environmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, "DELETE", InProject(state.Project.ValueString(), "environments", state.Key.ValueString()), nil, nil)
	if err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "remove the environment", err)
	}
}

// ImportState takes <project>/<key>, such as web/staging.
func (r *environment) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := importParts(&resp.Diagnostics, req.ID, 2, "<project>/<key>", "web/staging")
	if !ok {
		return
	}
	now, err := r.read(ctx, parts[0], parts[1])
	if err != nil {
		failed(&resp.Diagnostics, "read the environment", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
