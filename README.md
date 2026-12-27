# The CompanyFlags provider for Terraform and OpenTofu

Keeps a [CompanyFlags](https://company-flags.com) organization as code: projects, environments, feature flags, customers
with their own values, and roles. What it changes goes through the same checks, approvals and History as a change in the
console.

- [Every resource, with examples](https://registry.terraform.io/providers/companyflags/companyflags/latest/docs)
- [The guide](https://company-flags.com/integrations/terraform)

```hcl
terraform {
  required_providers {
    companyflags = {
      source  = "companyflags/companyflags"
      version = "~> 1.0"
    }
  }
}
```

## Change the provider

You need Go. The unit tests need nothing else:

```shell
go vet ./... && go test ./...
```

The acceptance tests run Terraform against a CompanyFlags server that you can throw away, with an access token that has
the role Admin:

```shell
TF_ACC=1 COMPANYFLAGS_URL=http://localhost:8787 COMPANYFLAGS_TOKEN=cfp_... go test ./...
```

The pages in `docs/` are written from the schemas, `examples/` and `templates/`. Write them again after a change:

```shell
cd tools && go generate ./...
```

## Release

Push a tag with the next patch version, such as `v1.0.1`. GitHub Actions builds, signs and releases it, and the registry
lists it a few minutes later.

## License

[Mozilla Public License 2.0](LICENSE)
