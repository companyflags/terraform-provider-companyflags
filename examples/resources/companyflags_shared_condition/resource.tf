resource "companyflags_shared_condition" "phones" {
  project     = "checkout"
  environment = "prod"
  key         = "phones"
  name        = "Phones"
  conditions = jsonencode([
    { field = "device.platform", op = "in", values = ["ios", "android"] },
  ])
}
