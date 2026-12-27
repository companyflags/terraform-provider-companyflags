//go:build generate

// Package tools writes docs/, the pages the Terraform registry shows, from the schemas, examples/ and templates/:
// cd tools && go generate ./...
package tools

import _ "github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs"

//go:generate go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-dir .. --provider-name companyflags
