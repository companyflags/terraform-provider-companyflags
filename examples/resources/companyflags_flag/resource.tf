resource "companyflags_flag" "banner" {
  project    = "checkout"
  key        = "top_banner"
  name       = "Top banner"
  value_type = "string"
  kind       = "config"
  tags       = ["web"]
  variants = [
    { key = "plain", value = jsonencode("plain") },
    { key = "bold", value = jsonencode("bold") },
  ]

  # The services that read it, in each environment
  services = {
    dev  = ["web"]
    prod = ["web"]
  }
}
