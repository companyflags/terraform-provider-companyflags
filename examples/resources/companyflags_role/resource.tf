resource "companyflags_role" "releaser" {
  key         = "releaser"
  label       = "Releaser"
  description = "Changes flags and approves the changes of others"
  changes     = true
  reviews     = true
}
