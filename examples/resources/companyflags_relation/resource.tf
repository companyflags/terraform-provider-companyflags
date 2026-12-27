# When new_payments is off, new_checkout is off too
resource "companyflags_relation" "checkout_needs_payments" {
  project    = "checkout"
  when_flag  = "new_payments"
  when_state = "off"
  flag       = "new_checkout"
  on         = ["dev", "prod"]
}
