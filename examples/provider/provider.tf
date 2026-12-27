terraform {
  required_providers {
    companyflags = {
      source  = "companyflags/companyflags"
      version = "~> 1.0"
    }
  }
}

# The address and the token come from COMPANYFLAGS_URL and COMPANYFLAGS_TOKEN
provider "companyflags" {}

resource "companyflags_project" "checkout" {
  key  = "checkout"
  name = "Checkout"
}

resource "companyflags_environment" "dev" {
  project = companyflags_project.checkout.key
  key     = "dev"
  name    = "Development"
}

resource "companyflags_flag" "new_checkout" {
  project    = companyflags_project.checkout.key
  key        = "new_checkout"
  name       = "New checkout"
  value_type = "bool"
  kind       = "config"
  variants = [
    { key = "on", value = jsonencode(true) },
    { key = "off", value = jsonencode(false) },
  ]
  depends_on = [companyflags_environment.dev]
}
