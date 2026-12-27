package provider

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// relation is a relation between two flags: what one gives, and what the other does then.
type relation struct{ base }

func newRelation() resource.Resource { return &relation{} }

type relationModel struct {
	Project    types.String `tfsdk:"project"`
	ID         types.String `tfsdk:"id"`
	WhenFlag   types.String `tfsdk:"when_flag"`
	WhenState  types.String `tfsdk:"when_state"`
	WhenValues types.Set    `tfsdk:"when_values"`
	Flag       types.String `tfsdk:"flag"`
	Serve      types.String `tfsdk:"serve"`
	On         types.Set    `tfsdk:"on"`
	Reason     types.String `tfsdk:"reason"`
}

type relationWhenJSON struct {
	Flag   string   `json:"flag"`
	State  string   `json:"state"`
	Values []string `json:"values"`
}

type relationDecidesJSON struct {
	Flag  string  `json:"flag"`
	Serve *string `json:"serve"`
}

type relationJSON struct {
	ID      int64               `json:"id"`
	When    relationWhenJSON    `json:"when"`
	Decides relationDecidesJSON `json:"decides"`
	On      []string            `json:"on"`
}

func (r *relation) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_relation"
}

func (r *relation) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A relation between two flags: when one is off, on or serves a value, the other turns off or serves one of its own. " +
			"What it says can't change while it is on, so another sentence is another relation.",
		Attributes: map[string]schema.Attribute{
			"project": projectAttribute(),
			"id": schema.StringAttribute{Computed: true, Description: "Its number in CompanyFlags.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"when_flag": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The key of the flag that decides."},
			"when_state": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "What it gives: on, off, serves or not_serves.",
				Validators: []validator.String{stringvalidator.OneOf("on", "off", "serves", "not_serves")}},
			"when_values": schema.SetAttribute{Optional: true, ElementType: types.StringType, Description: "Its variants' keys, for serves and not_serves.",
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()}},
			"flag":  schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The key of the flag it decides."},
			"serve": schema.StringAttribute{Optional: true, PlanModifiers: replace, Description: "The variant that flag serves then. Left out, it is turned off."},
			"on": schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				Description: "The environments it is on in. Where an environment needs approvals, a change is a request for review."},
			"reason": schema.StringAttribute{Optional: true, Description: "Why, for History and the reviewers. Not read back."},
		},
	}
}

func setOf(keys []string) types.Set {
	values := make([]attr.Value, len(keys))
	for i, k := range keys {
		values[i] = types.StringValue(k)
	}
	return types.SetValueMust(types.StringType, values)
}

// switches is what turns the environments a relation is on in (now) into those it should be (want): environment to on
// or off, in a steady order.
func switches(now, want []string) (envs []string, on map[string]bool) {
	on = map[string]bool{}
	for _, e := range now {
		on[e] = false
	}
	for _, e := range want {
		if _, there := on[e]; there {
			delete(on, e)
		} else {
			on[e] = true
		}
	}
	for e := range on {
		envs = append(envs, e)
	}
	sort.Strings(envs)
	return envs, on
}

func (r *relation) path(project, id string, more ...string) string {
	return InProject(project, append([]string{"relations", id}, more...)...)
}

func (r *relation) read(ctx context.Context, project, id string, reason types.String) (relationModel, []string, error) {
	var j relationJSON
	if err := r.client.Do(ctx, "GET", r.path(project, id), nil, &j); err != nil {
		return relationModel{}, nil, err
	}
	m := relationModel{Project: types.StringValue(project), ID: types.StringValue(fmt.Sprint(j.ID)), WhenFlag: types.StringValue(j.When.Flag),
		WhenState: types.StringValue(j.When.State), WhenValues: types.SetNull(types.StringType), Flag: types.StringValue(j.Decides.Flag),
		Serve: optional(j.Decides.Serve), On: setOf(j.On), Reason: reason}
	if len(j.When.Values) > 0 {
		m.WhenValues = setOf(j.When.Values)
	}
	return m, j.On, nil
}

// turn switches the relation in every environment where it isn't as wanted. Each is tried: the requests filed where
// approval is needed are one PendingError, and any other refusal stops it.
func (r *relation) turn(ctx context.Context, m relationModel, now, want []string) error {
	var pending PendingError
	envs, on := switches(now, want)
	for _, env := range envs {
		body := map[string]any{"on": on[env]}
		if s := str(m.Reason); s != nil {
			body["reason"] = *s
		}
		err := r.client.Do(ctx, "PUT", r.path(m.Project.ValueString(), m.ID.ValueString(), "environments", env), body, nil)
		if p, ok := err.(*PendingError); ok {
			pending.Requests = append(pending.Requests, p.Requests...)
		} else if err != nil {
			return fmt.Errorf("%s: %w", env, err)
		}
	}
	if len(pending.Requests) > 0 {
		return &pending
	}
	return nil
}

func keysOf(ctx context.Context, s types.Set, d *diag.Diagnostics) []string {
	keys := []string{}
	if !s.IsNull() && !s.IsUnknown() {
		d.Append(s.ElementsAs(ctx, &keys, false)...)
	}
	return keys
}

func (r *relation) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan relationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	values, on := keysOf(ctx, plan.WhenValues, &resp.Diagnostics), keysOf(ctx, plan.On, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{
		"when":    relationWhenJSON{Flag: plan.WhenFlag.ValueString(), State: plan.WhenState.ValueString(), Values: values},
		"decides": relationDecidesJSON{Flag: plan.Flag.ValueString(), Serve: str(plan.Serve)},
	}
	var made relationJSON
	if err := r.client.Do(ctx, "POST", InProject(plan.Project.ValueString(), "relations"), body, &made); err != nil {
		failed(&resp.Diagnostics, "make the relation", err)
		return
	}
	plan.ID = types.StringValue(fmt.Sprint(made.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	err := r.turn(ctx, plan, nil, on)
	if _, waits := err.(*PendingError); waits {
		// an error here would have Terraform make the relation again: the next plan reads where it is on
		resp.Diagnostics.AddWarning("The relation is made, and not on everywhere yet", err.Error())
	} else if err != nil {
		failed(&resp.Diagnostics, "switch the relation on", err)
	}
}

func (r *relation) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state relationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, _, err := r.read(ctx, state.Project.ValueString(), state.ID.ValueString(), state.Reason)
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the relation", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *relation) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan relationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	want := keysOf(ctx, plan.On, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	project, id := plan.Project.ValueString(), plan.ID.ValueString()
	_, on, err := r.read(ctx, project, id, plan.Reason)
	if err == nil {
		err = r.turn(ctx, plan, on, want)
	}
	if err != nil {
		failed(&resp.Diagnostics, "switch the relation", err)
	}
	// as it is now, whatever was refused or waits
	now, _, err := r.read(ctx, project, id, plan.Reason)
	if err != nil {
		failed(&resp.Diagnostics, "read the relation", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

// Delete switches it off everywhere, then removes it. Where switching it off needs approval, it stays until then.
func (r *relation) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state relationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project, id := state.Project.ValueString(), state.ID.ValueString()
	_, on, err := r.read(ctx, project, id, state.Reason)
	if err == nil {
		err = r.turn(ctx, state, on, nil)
	}
	if err == nil {
		err = r.client.Do(ctx, "DELETE", r.path(project, id), nil, nil)
	}
	if err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "remove the relation", err)
	}
}

// ImportState takes <project>/<id>, such as web/12.
func (r *relation) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := importParts(&resp.Diagnostics, req.ID, 2, "<project>/<id>", "web/12")
	if !ok {
		return
	}
	now, _, err := r.read(ctx, parts[0], parts[1], types.StringNull())
	if err != nil {
		failed(&resp.Diagnostics, "read the relation", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}
