// The CompanyFlags provider for Terraform and OpenTofu: the organization as code, on the stable API (/api/v1).
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/companyflags/terraform-provider-companyflags/internal/provider"
)

// version is set at build time: go build -ldflags "-X main.version=1.0.0"
var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "run with a debugger attached")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/companyflags/companyflags",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
