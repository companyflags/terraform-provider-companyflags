// Package provider is the CompanyFlags provider: projects, environments, flags, tenants and their own values, tenant
// levels, shared conditions, relations between flags and roles as resources, each on the management API
// (https://company-flags.com/reference/api/management). What names a `project` is in that project; the rest are the
// organization's.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

type companyflags struct{ version string }

// New makes the provider, for providerserver.Serve.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &companyflags{version: version} }
}

type providerModel struct {
	URL   types.String `tfsdk:"url"`
	Token types.String `tfsdk:"token"`
}

func (p *companyflags) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "companyflags"
	resp.Version = p.version
}

func (p *companyflags) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Keeps a CompanyFlags organization as code: projects, environments, flags, tenants and roles.",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{Optional: true,
				Description: "The address of your organization, such as https://flags.example.com. Or set COMPANYFLAGS_URL."},
			"token": schema.StringAttribute{Optional: true, Sensitive: true,
				Description: "An access token (cfp_…). Projects, environments, tenant levels and roles need one made with the role Admin. Or set COMPANYFLAGS_TOKEN."},
		},
	}
}

func (p *companyflags) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var m providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	url, token := m.URL.ValueString(), m.Token.ValueString()
	if url == "" {
		url = os.Getenv("COMPANYFLAGS_URL")
	}
	if token == "" {
		token = os.Getenv("COMPANYFLAGS_TOKEN")
	}
	if url == "" {
		resp.Diagnostics.AddAttributeError(path.Root("url"), "No server address", "Set url, or COMPANYFLAGS_URL.")
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("token"), "No access token", "Set token, or COMPANYFLAGS_TOKEN.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	c := NewClient(url, token, p.version)
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *companyflags) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newProject, newEnvironment, newFlag, newTenantLevels, newTenant, newTenantValue, newSharedCondition, newRelation, newRole,
	}
}

func (p *companyflags) DataSources(context.Context) []func() datasource.DataSource { return nil }

// base is what every resource shares: the client, from the provider.
type base struct{ client *Client }

func (b *base) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", "This is a bug in the provider.")
		return
	}
	b.client = c
}

// importParts splits an import ID into its n parts, joined by "/", none empty: false (with the diagnostic) when it
// isn't so. shape is what it is, for the message: <project>/<key>.
func importParts(d *diag.Diagnostics, id string, n int, shape, example string) ([]string, bool) {
	parts := strings.SplitN(id, "/", n)
	for _, p := range parts {
		if p == "" {
			parts = nil
		}
	}
	if len(parts) != n {
		d.AddError("Import as "+shape, fmt.Sprintf("such as %s, not %q", example, id))
		return nil, false
	}
	return parts, true
}

// failed adds err as the diagnostic for what was being done.
func failed(d *diag.Diagnostics, doing string, err error) {
	d.AddError("Could not "+doing, err.Error())
}

// str and its kin: a value to send, nil when it isn't set.
func str(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// jsonValue is JSON from the API written as jsonencode writes it in a config, with the functions Terraform itself uses.
// Databases keep fields in an order of their own: as they come, a plan after an import would change what is the same.
func jsonValue(raw json.RawMessage) jsontypes.Normalized {
	if v, err := stdlib.JSONDecode(cty.StringVal(string(raw))); err == nil {
		if encoded, err := stdlib.JSONEncode(v); err == nil {
			return jsontypes.NewNormalizedValue(encoded.AsString())
		}
	}
	return jsontypes.NewNormalizedValue(string(raw))
}

// optional is the string from the API as Terraform keeps it: null for none.
func optional(s *string) types.String {
	if s == nil {
		return types.StringNull()
	}
	return types.StringValue(*s)
}
