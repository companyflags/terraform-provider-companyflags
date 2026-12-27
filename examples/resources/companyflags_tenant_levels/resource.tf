resource "companyflags_tenant_levels" "all" {
  tenant_levels = [
    { key = "company", singular = "company", plural = "companies" },
    { key = "brand", singular = "brand", plural = "brands" },
  ]
}
