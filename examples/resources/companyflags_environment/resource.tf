resource "companyflags_environment" "staging" {
  project   = "checkout"
  key       = "staging"
  name      = "Staging"
  approvals = 1
}
