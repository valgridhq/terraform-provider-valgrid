# Terraform provider for Valgrid

Manage [Valgrid](https://valgrid.io) internal DNS as code with Terraform or OpenTofu: namespaces, zones, records,
agents, teams, users and API tokens.

```hcl
terraform {
  required_providers {
    valgrid = {
      source  = "valgridhq/valgrid"
      version = "~> 0.1"
    }
  }
}

provider "valgrid" {} # reads VALGRID_API_KEY

data "valgrid_namespace" "default" {
  name = "Default"
}

resource "valgrid_zone" "corp" {
  namespace_id = data.valgrid_namespace.default.id
  name         = "corp.internal"
}

resource "valgrid_rrset" "www" {
  zone_id = valgrid_zone.corp.id
  name    = "www"
  type    = "A"
  records = ["10.0.0.10", "10.0.0.11"]
}
```

The documentation for every resource and data source is in [docs](docs) and on the Terraform Registry.

## Development

The provider is developed in the Valgrid monorepo and published here on each release, so pull requests to this
repository are ported there by the maintainers.

Requirements: Go (see `go.mod`) and Terraform 1.0 or later, or OpenTofu.

```shell
go build ./...
go test ./...                                   # unit tests
go tool tfplugindocs generate --provider-name valgrid   # regenerate docs/ after schema or example changes
```

Acceptance tests create and delete real objects. Run them against a test tenant only, with a token that has every
permission:

```shell
export VALGRID_API_URL=http://localhost:8080 VALGRID_API_KEY=vgt_...
TF_ACC=1 go test ./internal/provider -run '^TestAcc'
```

To try a local build, add a `dev_overrides` entry for `valgridhq/valgrid` pointing at your `$GOPATH/bin` in
`~/.terraformrc` and run `go install`.

## Releases

Versions follow semantic versioning; see [CHANGELOG.md](CHANGELOG.md). Releases are signed, and published from
GitHub releases to the Terraform Registry (`registry.terraform.io/valgridhq/valgrid`) and the OpenTofu registry.

## Licence

[MPL-2.0](LICENSE)
