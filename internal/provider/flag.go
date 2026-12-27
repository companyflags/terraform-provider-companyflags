package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type flagResource struct{ base }

func newFlag() resource.Resource { return &flagResource{} }

type variantModel struct {
	Key   types.String         `tfsdk:"key"`
	Value jsontypes.Normalized `tfsdk:"value"`
}

type flagModel struct {
	Project     types.String   `tfsdk:"project"`
	Key         types.String   `tfsdk:"key"`
	ValueType   types.String   `tfsdk:"value_type"`
	Kind        types.String   `tfsdk:"kind"`
	Name        types.String   `tfsdk:"name"`
	Description types.String   `tfsdk:"description"`
	Owner       types.String   `tfsdk:"owner"`
	RemoveBy    types.String   `tfsdk:"remove_by"`
	Tags        types.Set      `tfsdk:"tags"`
	Variants    []variantModel `tfsdk:"variants"`
	Services    types.Map      `tfsdk:"services"`
	Reason      types.String   `tfsdk:"reason"`
}

type variantJSON struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type flagJSON struct {
	Key         string              `json:"key"`
	ValueType   string              `json:"valueType"`
	Kind        string              `json:"kind"`
	Name        *string             `json:"name"`
	Description *string             `json:"description"`
	Owner       *string             `json:"owner"`
	RemoveBy    *string             `json:"removeBy"`
	Tags        []string            `json:"tags"`
	Variants    []variantJSON       `json:"variants"`
	Services    map[string][]string `json:"services"`
}

var serviceSets = types.SetType{ElemType: types.StringType}

func (r *flagResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_flag"
}

func (r *flagResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A flag's definition: what it is, its variants and the services it is sent to. A new flag is off in every " +
			"environment. Turn it on and set its rules in CompanyFlags or with its management API. Destroying it archives " +
			"the flag, and its key stays taken.",
		Attributes: map[string]schema.Attribute{
			"project": projectAttribute(),
			"key": schema.StringAttribute{Required: true, PlanModifiers: replace,
				Description: "Its key: lowercase letters, digits and underscores, such as new_checkout. It can't change."},
			"value_type": schema.StringAttribute{Required: true, PlanModifiers: replace,
				Description: "What its values are: bool, string, number or json. It can't change.",
				Validators:  []validator.String{stringvalidator.OneOf("bool", "string", "number", "json")}},
			"kind": schema.StringAttribute{Required: true,
				Description: "What it is for: release, kill_switch, ops, experiment, config or permission.",
				Validators:  []validator.String{stringvalidator.OneOf("release", "kill_switch", "ops", "experiment", "config", "permission")}},
			"name":        schema.StringAttribute{Optional: true, Description: "Its name."},
			"description": schema.StringAttribute{Optional: true, Description: "What it is for."},
			"owner":       schema.StringAttribute{Optional: true, Description: "Who owns it: a person's key."},
			"remove_by": schema.StringAttribute{Optional: true,
				Description: "When it should be gone, YYYY-MM-DD. Release and experiment flags need one."},
			"tags": schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Description: "Its tags.",
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()}},
			"variants": schema.ListNestedAttribute{Required: true, Description: "Its variants, the first served by default.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"key": schema.StringAttribute{Required: true, Description: "Its key, such as on."},
					"value": schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{},
						Description: "The value as JSON: jsonencode(true), jsonencode(\"blue\")."},
				}}},
			"services": schema.MapAttribute{Optional: true, Computed: true, ElementType: serviceSets,
				Description:   "Per environment, the services it is sent to: { prod = [\"web\"] }. Where an environment needs approvals, a change is a request for review.",
				PlanModifiers: []planmodifier.Map{mapplanmodifier.UseStateForUnknown()}},
			"reason": schema.StringAttribute{Optional: true,
				Description: "Why, for History and the reviewers. Not read back."},
		},
	}
}

func variantsJSON(vs []variantModel) []variantJSON {
	out := make([]variantJSON, len(vs))
	for i, v := range vs {
		out[i] = variantJSON{Key: v.Key.ValueString(), Value: json.RawMessage(v.Value.ValueString())}
	}
	return out
}

func servicesJSON(ctx context.Context, m types.Map, d *diag.Diagnostics) map[string][]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	out := map[string][]string{}
	d.Append(m.ElementsAs(ctx, &out, false)...)
	for env := range out {
		sort.Strings(out[env])
	}
	return out
}

func (r *flagResource) read(ctx context.Context, project, key string, was flagModel) (flagModel, diag.Diagnostics) {
	var d diag.Diagnostics
	var f flagJSON
	if err := r.client.Do(ctx, "GET", InProject(project, "flags", key), nil, &f); err != nil {
		if IsNotFound(err) {
			return flagModel{}, nil
		}
		failed(&d, "read the flag", err)
		return was, d
	}
	m := flagModel{Project: types.StringValue(project), Key: types.StringValue(f.Key), ValueType: types.StringValue(f.ValueType), Kind: types.StringValue(f.Kind),
		Name: optional(f.Name), Description: optional(f.Description), Owner: optional(f.Owner), RemoveBy: optional(f.RemoveBy), Reason: was.Reason}
	tags := make([]attr.Value, len(f.Tags))
	for i, t := range f.Tags {
		tags[i] = types.StringValue(t)
	}
	m.Tags = types.SetValueMust(types.StringType, tags)
	for _, v := range f.Variants {
		m.Variants = append(m.Variants, variantModel{Key: types.StringValue(v.Key), Value: jsontypes.NewNormalizedValue(string(v.Value))})
	}
	services := map[string]attr.Value{}
	for env, list := range f.Services {
		s := make([]attr.Value, len(list))
		for i, k := range list {
			s[i] = types.StringValue(k)
		}
		services[env] = types.SetValueMust(types.StringType, s)
	}
	// an environment the config names with no services is as the API answers it: not there
	if !was.Services.IsNull() && !was.Services.IsUnknown() {
		for env, v := range was.Services.Elements() {
			if _, ok := services[env]; !ok && len(v.(types.Set).Elements()) == 0 {
				services[env] = types.SetValueMust(types.StringType, nil)
			}
		}
	}
	m.Services = types.MapValueMust(serviceSets, services)
	return m, d
}

func (r *flagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan flagModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{
		"key": plan.Key.ValueString(), "valueType": plan.ValueType.ValueString(), "kind": plan.Kind.ValueString(),
		"variants": variantsJSON(plan.Variants), "name": str(plan.Name), "description": str(plan.Description),
		"owner": str(plan.Owner), "removeBy": str(plan.RemoveBy),
	}
	if !plan.Tags.IsNull() && !plan.Tags.IsUnknown() {
		var tags []string
		resp.Diagnostics.Append(plan.Tags.ElementsAs(ctx, &tags, false)...)
		body["tags"] = tags
	}
	if s := servicesJSON(ctx, plan.Services, &resp.Diagnostics); s != nil {
		body["services"] = s
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Do(ctx, "POST", InProject(plan.Project.ValueString(), "flags"), body, nil); err != nil {
		failed(&resp.Diagnostics, "make the flag", err)
		return
	}
	now, d := r.read(ctx, plan.Project.ValueString(), plan.Key.ValueString(), plan)
	resp.Diagnostics.Append(d...)
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *flagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state flagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, d := r.read(ctx, state.Project.ValueString(), state.Key.ValueString(), state)
	resp.Diagnostics.Append(d...)
	if now.Key.IsNull() && !d.HasError() {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *flagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state flagModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// what is cleared is sent as null; services in an environment no longer named are sent as none
	body := map[string]any{
		"kind": plan.Kind.ValueString(), "name": str(plan.Name), "description": str(plan.Description),
		"owner": str(plan.Owner), "removeBy": str(plan.RemoveBy), "variants": variantsJSON(plan.Variants),
	}
	if s := str(plan.Reason); s != nil {
		body["reason"] = *s
	}
	if !plan.Tags.IsUnknown() {
		tags := []string{}
		if !plan.Tags.IsNull() {
			resp.Diagnostics.Append(plan.Tags.ElementsAs(ctx, &tags, false)...)
		}
		body["tags"] = tags
	}
	if s := servicesJSON(ctx, plan.Services, &resp.Diagnostics); s != nil {
		for env := range servicesJSON(ctx, state.Services, &resp.Diagnostics) {
			if _, ok := s[env]; !ok {
				s[env] = []string{}
			}
		}
		body["services"] = s
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Do(ctx, "PATCH", InProject(plan.Project.ValueString(), "flags", plan.Key.ValueString()), body, nil); err != nil {
		failed(&resp.Diagnostics, "change the flag", err)
		return
	}
	now, d := r.read(ctx, plan.Project.ValueString(), plan.Key.ValueString(), plan)
	resp.Diagnostics.Append(d...)
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *flagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state flagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{}
	if s := str(state.Reason); s != nil {
		body["reason"] = *s
	}
	if err := r.client.Do(ctx, "DELETE", InProject(state.Project.ValueString(), "flags", state.Key.ValueString()), body, nil); err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "archive the flag", err)
	}
}

// ImportState takes <project>/<key>, such as web/new_checkout.
func (r *flagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := importParts(&resp.Diagnostics, req.ID, 2, "<project>/<key>", "web/new_checkout")
	if !ok {
		return
	}
	now, d := r.read(ctx, parts[0], parts[1], flagModel{Services: types.MapNull(serviceSets), Reason: types.StringNull()})
	resp.Diagnostics.Append(d...)
	if now.Key.IsNull() && !d.HasError() {
		resp.Diagnostics.AddError("Could not read the flag", fmt.Sprintf("there is no flag %q in project %q", parts[1], parts[0]))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
