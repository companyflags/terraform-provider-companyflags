package provider

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// These run Terraform against a real server, with TF_ACC=1, COMPANYFLAGS_URL and COMPANYFLAGS_TOKEN (a token with the
// role Admin). It is a server to throw away: its tenant levels are replaced, and the keys of archived flags stay taken.
var factories = map[string]func() (tfprotov6.ProviderServer, error){
	"companyflags": providerserver.NewProtocol6WithError(New("test")()),
}

// everything is every resource, in a project of its own. A flag keeps the last environment of its project from being
// removed, and an archived one counts, so the flags are in the project the server starts with (COMPANYFLAGS_PROJECT).
const everything = `
resource "companyflags_project" "shop" {
  key         = "tf-shop"
  name        = "Shop"
  flag_naming = { pattern = "(web|ios)_.+", example = "web_new_checkout" }
}

resource "companyflags_environment" "shop_dev" {
  project = companyflags_project.shop.key
  key     = "dev"
  name    = "Development"
}

resource "companyflags_environment" "qa" {
  project = "PROJECT"
  key     = "tf-qa"
  name    = "Quality"
}

resource "companyflags_tenant_levels" "all" {
  tenant_levels = [
    { key = "company", singular = "company", plural = "companies" },
    { key = "brand", singular = "brand", plural = "brands" },
  ]
}

resource "companyflags_tenant" "globex" {
  tenant_level = "company"
  key          = "tf-globex"
  name         = "Globex"
  depends_on   = [companyflags_tenant_levels.all]
}

resource "companyflags_tenant" "lumen" {
  tenant_level = "brand"
  key          = "tf-lumen"
  name         = "Lumen"
  parent       = companyflags_tenant.globex.key
}

resource "companyflags_flag" "banner" {
  project     = "PROJECT"
  key         = "tf_banner"
  value_type  = "string"
  kind        = "config"
  name        = "Top banner"
  description = "The strip above every page"
  tags        = ["web"]
  variants = [
    { key = "plain", value = jsonencode("plain") },
    { key = "bold", value = jsonencode("bold") },
  ]
  depends_on = [companyflags_environment.qa]
}

resource "companyflags_flag" "banner_close" {
  project    = "PROJECT"
  key        = "tf_banner_close"
  value_type = "bool"
  kind       = "release"
  remove_by  = "2099-12-31"
  variants = [
    { key = "on", value = jsonencode(true) },
    { key = "off", value = jsonencode(false) },
  ]
  depends_on = [companyflags_environment.qa]
}

resource "companyflags_tenant_value" "globex_banner" {
  project     = "PROJECT"
  environment = companyflags_environment.qa.key
  flag        = companyflags_flag.banner.key
  tenant      = companyflags_tenant.globex.key
  value       = jsonencode("bold")
}

resource "companyflags_relation" "close_needs_banner" {
  project    = "PROJECT"
  when_flag  = companyflags_flag.banner.key
  when_state = "off"
  flag       = companyflags_flag.banner_close.key
  on         = [companyflags_environment.qa.key]
}

resource "companyflags_shared_condition" "phones" {
  project     = "PROJECT"
  environment = companyflags_environment.qa.key
  key         = "tf-phones"
  name        = "Phones"
  conditions  = jsonencode([{ field = "device.platform", op = "in", values = ["ios", "android"] }])
}

resource "companyflags_role" "releaser" {
  key     = "tf_releaser"
  label   = "Releaser"
  changes = true
  reason  = "Releases are theirs"
}
`

// changed is everything after a change to each resource.
var changed = strings.NewReplacer(
	`"Shop"`, `"Web shop"`,
	`  flag_naming = { pattern = "(web|ios)_.+", example = "web_new_checkout" }`+"\n", ``,
	`"Development"`, `"Dev"`,
	`"Quality"`, `"Quality assurance"`,
	`plural = "brands"`, `plural = "labels"`,
	`"Globex"`, `"Globex Corp"`,
	`"Lumen"`, `"Lumen Lights"`,
	`"Top banner"`, `"Top strip"`,
	`  description = "The strip above every page"`+"\n", ``,
	`["web"]`, `["web", "top"]`,
	`jsonencode("bold") },`, `jsonencode("BOLD") },`,
	`value       = jsonencode("bold")`, `value       = jsonencode("plain")`,
	`on         = [companyflags_environment.qa.key]`, `on         = []`,
	`["ios", "android"]`, `["ios"]`,
	`"Phones"`, `"iPhones"`,
	`changes = true`, "changes = true\n  reviews = true",
).Replace(everything)

func imported(name, id string) resource.TestStep {
	return resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateId: id,
		ImportStateVerifyIdentifierAttribute: "key", ImportStateVerifyIgnore: []string{"reason"}}
}

func TestAccEveryResource(t *testing.T) {
	project := os.Getenv("COMPANYFLAGS_PROJECT")
	if project == "" {
		project = "default"
	}
	in := func(config string) string { return strings.ReplaceAll(config, "PROJECT", project) }
	value := imported("companyflags_tenant_value.globex_banner", project+"/tf-qa/tf_banner/tf-globex")
	value.ImportStateVerifyIdentifierAttribute = "tenant"
	levels := imported("companyflags_tenant_levels.all", "tenant_levels")
	levels.ImportStateVerifyIdentifierAttribute = "id"
	relation := imported("companyflags_relation.close_needs_banner", "")
	relation.ImportStateVerifyIdentifierAttribute = "id"
	relation.ImportStateIdFunc = func(s *terraform.State) (string, error) {
		return project + "/" + s.RootModule().Resources["companyflags_relation.close_needs_banner"].Primary.ID, nil
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{ // each is planned again after it: a plan that isn't empty then fails it
			{Config: in(everything)},
			{Config: in(changed)},
			imported("companyflags_project.shop", "tf-shop"),
			imported("companyflags_environment.qa", project+"/tf-qa"),
			levels,
			imported("companyflags_tenant.lumen", "brand/tf-lumen"),
			imported("companyflags_flag.banner", project+"/tf_banner"),
			value,
			relation,
			imported("companyflags_shared_condition.phones", project+"/tf-qa/tf-phones"),
			imported("companyflags_role.releaser", "tf_releaser"),
		},
	})
}

func TestAccMistakesAreFoundInThePlan(t *testing.T) {
	step := func(config, says string) resource.TestStep {
		return resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(says)}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			step(`resource "companyflags_flag" "x" {
  project    = "default"
  key        = "x"
  value_type = "text"
  kind       = "config"
  variants   = []
}`, `value_type value must be one of`),
			step(`resource "companyflags_role" "x" {
  key           = "x"
  label         = "X"
  changes       = true
  pauses_groups = false
}`, `A role that changes flags can pause groups`),
		},
	})
}
