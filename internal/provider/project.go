package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// projectAttribute is the project a resource is in, by its key: set once, since a resource can't move to another.
func projectAttribute() schema.StringAttribute {
	return schema.StringAttribute{Required: true, Description: "The project's key, such as web. It can't change.",
		PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}}
}

// project is a project: one product, with its own environments, services and flags.
type project struct{ base }

func newProject() resource.Resource { return &project{} }

type projectModel struct {
	Key  types.String `tfsdk:"key"`
	Name types.String `tfsdk:"name"`
	// nil: new flags may have any key
	FlagNaming *flagNamingModel `tfsdk:"flag_naming"`
}

type flagNamingModel struct {
	Pattern     types.String `tfsdk:"pattern"`
	Example     types.String `tfsdk:"example"`
	Description types.String `tfsdk:"description"`
}

type projectJSON struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// sent as null too: that removes the rule
	FlagNaming *flagNamingJSON `json:"flagNaming"`
}

type flagNamingJSON struct {
	Pattern     string  `json:"pattern"`
	Example     string  `json:"example"`
	Description *string `json:"description"`
}

// json is the project as the API takes it.
func (m projectModel) json() projectJSON {
	p := projectJSON{Key: m.Key.ValueString(), Name: m.Name.ValueString()}
	if n := m.FlagNaming; n != nil {
		p.FlagNaming = &flagNamingJSON{Pattern: n.Pattern.ValueString(), Example: n.Example.ValueString(), Description: n.Description.ValueStringPointer()}
	}
	return p
}

// model is the project as Terraform's state holds it.
func (p projectJSON) model() projectModel {
	m := projectModel{Key: types.StringValue(p.Key), Name: types.StringValue(p.Name)}
	if n := p.FlagNaming; n != nil {
		m.FlagNaming = &flagNamingModel{Pattern: types.StringValue(n.Pattern), Example: types.StringValue(n.Example), Description: types.StringPointerValue(n.Description)}
	}
	return m
}

func (r *project) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *project) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A project: one product, with its own environments, services and flags. It is made empty. " +
			"Destroying it deletes it, once it is empty, and never the organization's last.",
		Attributes: map[string]schema.Attribute{
			"key": schema.StringAttribute{Required: true, Description: "Its key, such as checkout: in every address and SDK setup that names it. It can't change.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"name": schema.StringAttribute{Required: true, Description: "Its name."},
			"flag_naming": schema.SingleNestedAttribute{Optional: true, Description: "The format every new flag's key must have in it. Left out: any key. Flags already there keep theirs.",
				Attributes: map[string]schema.Attribute{
					"pattern":     schema.StringAttribute{Required: true, Description: "A regular expression (RE2) for the whole key, such as (web|ios)_.+"},
					"example":     schema.StringAttribute{Required: true, Description: "A key that follows it, such as web_new_checkout: shown to people who name a flag."},
					"description": schema.StringAttribute{Optional: true, Description: "The rule in words, shown when a key doesn't follow it."},
				}},
		},
	}
}

func (r *project) read(ctx context.Context, key string) (projectModel, error) {
	var p projectJSON
	err := r.client.Do(ctx, "GET", PathOf("projects", key), nil, &p)
	return p.model(), err
}

func (r *project) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Do(ctx, "POST", "/projects", plan.json(), nil); err != nil {
		failed(&resp.Diagnostics, "make the project", err)
		return
	}
	now, err := r.read(ctx, plan.Key.ValueString())
	if err != nil {
		failed(&resp.Diagnostics, "read the project", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *project) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	now, err := r.read(ctx, state.Key.ValueString())
	if IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		failed(&resp.Diagnostics, "read the project", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *project) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := plan.Key.ValueString()
	if err := r.client.Do(ctx, "PATCH", PathOf("projects", key), plan.json(), nil); err != nil {
		failed(&resp.Diagnostics, "change the project", err)
		return
	}
	now, err := r.read(ctx, key)
	if err != nil {
		failed(&resp.Diagnostics, "read the project", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, now)...)
}

func (r *project) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Do(ctx, "DELETE", PathOf("projects", state.Key.ValueString()), nil, nil); err != nil && !IsNotFound(err) {
		failed(&resp.Diagnostics, "delete the project", err)
	}
}

func (r *project) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("key"), req, resp)
}
