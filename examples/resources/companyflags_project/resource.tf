resource "companyflags_project" "checkout" {
  key  = "checkout"
  name = "Checkout"

  # Optional: every new flag's key must follow this
  flag_naming = {
    pattern     = "(web|ios)_.+"
    example     = "web_new_checkout"
    description = "Start with the app: web_ or ios_"
  }
}
