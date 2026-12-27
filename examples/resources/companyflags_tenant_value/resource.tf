# Globex bought 500 seats, whatever everyone else gets
resource "companyflags_tenant_value" "globex_seats" {
  project     = "checkout"
  environment = "prod"
  flag        = "seats"
  tenant      = "globex"
  value       = jsonencode(500)
  reason      = "Contract 1204"
}
