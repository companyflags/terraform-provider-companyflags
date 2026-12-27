resource "companyflags_tenant" "globex" {
  tenant_level = "company"
  key          = "globex"
  name         = "Globex"
}

# A brand of Globex. An admin adds the attribute "plan" in CompanyFlags first
resource "companyflags_tenant" "lumen" {
  tenant_level = "brand"
  key          = "lumen"
  name         = "Lumen"
  parent       = companyflags_tenant.globex.key
  attributes   = jsonencode({ plan = "team" })
}
