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

// sharedCondition is a shared condition (what other tools call a segment), in one environment.
type sharedCondition struct{ base }

func newSharedCondition() resource.Resource { return &sharedCondition{} }

type sharedConditionModel struct {
	Project     types.String         `tfsdk:"project"`
	Environment types.String         `tfsdk:"environment"`
	Key         types.String         `tfsdk:"key"`
	Name        types.String         `tfsdk:"name"`
	Conditions  jsontypes.Normalized `tfsdk:"conditions"`
	Version     types.Int64          `tfsdk:"version"`
	Reason      types.String         `tfsdk:"reason"`
}

type sharedConditionJSON struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	Version    int64           `json:"version"`
	Conditions json.RawMessage `json:"conditions"`
}

func (r *sharedCondition) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_shared_condition"
}

func (r *sharedCondition) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A shared condition (a segment) in one environment: checks that rules in many flags use, and that change with it. " +
			"Destroying it is refused while a rule uses it.",
		Attributes: map[string]schema.Attribute{
			"project":     projectAttribute(),
			"environment": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The environment's key."},
			"key":         schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Its key, such as beta-testers."},
			"name":        schema.StringAttribute{Required: true, Description: "Its name."},
			"conditions": schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{},
				Description: "Its checks as JSON: jsonencode([{ field = \"device.platform\", op = \"in\", values = [\"ios\"] }])."},
			"version": schema.Int64Attribute{Computed: true, Description: "Its version now: each change makes the next one."},
			"reason":  schema.StringAttribute{Optional: true, Description: "Why, for History and the reviewers. Not read back."},
		},
	}
}

func (r *sharedCondition) read(ctx context.Context, project, env, key string, was sharedConditionModel) (sharedConditionModel, error) {
	var s sharedConditionJSON
	if err := r.client.Do(ctx, "GET", InProject(project, "environments", env, "shared-conditions", key), nil, &s); err != nil {
		return was, err
	}
	return sharedConditionModel{Project: types.StringValue(project), Environment: types.StringValue(env), Key: types.StringValue(s.Key), Name: types.StringValue(s.Name),
		Conditions: jsontypes.NewNormalizedValue(string(s.Conditions)), Version: types.Int64Value(s.Version), Reason: was.Reason}, nil
}

func (r *sharedCondition) put(ctx context.Context, plan sharedConditionModel, version int64) (sharedConditionModel, error) {
	body := map[string]any{"name": plan.Name.ValueString(), "version": version, "conditions": json.RawMessage(plan.Conditions.ValueString())}
	if s := str(plan.Reason); s != nil {
		body["reason"] = *s
	}
	project, env, key := plan.Project.ValueString(), plan.Environment.ValueString(), plan.Key.ValueString()
	if err := r.client.Do(ctx, "PUT", InProject(project, "environments", env, "shared-conditions", key), body, nil); err != nil {
		return plan, err
	}
	return r.read(ctx, project, env, key, plan)
}

func (r *sharedCondition) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan sharedConditionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.put(ctx, plan, 0)
	if err != nil {
		failed(&resp.Diagnostics, "make the shared condition", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *sharedCondition) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state sharedConditionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.read(ctx, state.Project.ValueString(), state.Environment.ValueString(), state.Key.ValueString(), state)
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the shared condition", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *sharedCondition) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state sharedConditionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// from the version Terraform read: a change made in between is a conflict, not overwritten
	now, err := r.put(ctx, plan, state.Version.ValueInt64())
	if err != nil {
		failed(&resp.Diagnostics, "change the shared condition", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *sharedCondition) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state sharedConditionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"version": state.Version.ValueInt64()}
	if s := str(state.Reason); s != nil {
		body["reason"] = *s
	}
	path := InProject(state.Project.ValueString(), "environments", state.Environment.ValueString(), "shared-conditions", state.Key.ValueString())
	if err := r.client.Do(ctx, "DELETE", path, body, nil); err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "remove the shared condition", err)
	}
}

// ImportState takes <project>/<environment>/<key>, such as web/prod/beta-testers.
func (r *sharedCondition) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := importParts(&resp.Diagnostics, req.ID, 3, "<project>/<environment>/<key>", "web/prod/beta-testers")
	if !ok {
		return
	}
	now, err := r.read(ctx, parts[0], parts[1], parts[2], sharedConditionModel{Reason: types.StringNull()})
	if err != nil {
		failed(&resp.Diagnostics, "read the shared condition", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
