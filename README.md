# terraform-provider-autodl

Unofficial Terraform provider and safety-oriented CLI for the
[AutoDL Container Instance Pro API](https://www.autodl.com/docs/instance_pro_api/).

> This community project is not affiliated with, endorsed by, or sponsored by
> AutoDL. Powering on or creating an instance can incur charges. Releasing an
> instance is irreversible.

The project has two entry points:

- `autodl_pro_instance`: declarative lifecycle management for AutoDL Pro
  instances;
- `autodlctl`: deliberate day-to-day operations such as listing, power control,
  image management, balance checks, and SSH endpoint lookup.

## Status

This project is an early community release. It covers every operation currently
documented by the **Container Instance Pro API** when the Terraform provider and
CLI are considered together. It does not cover every feature in the AutoDL web
console or the separate enterprise Elastic Deployment API.

See [API coverage](docs/api-coverage.md) for the exact boundary and
[existing community tools](docs/alternatives.md) before choosing a client.

## Safety properties

- API responses containing `root_password` or `jupyter_token` are decoded into
  models that omit those fields, so they do not enter Terraform state or normal
  CLI output.
- Ambiguous create requests are never retried because AutoDL does not document
  an idempotency key.
- The Terraform resource supports a post-create `max_payg_price` guard and
  attempts to stop and release an instance that exceeds it.
- Power commands require `--yes`; release requires repeating the exact instance
  ID; image save requires a stopped instance.
- The CLI has no `--token` flag, avoiding accidental exposure through shell
  history and process listings.

## Install the CLI

Go 1.24 or later is required.

```bash
go install github.com/fuergaosi233/terraform-provider-autodl/cmd/autodlctl@latest
autodlctl version
```

Until versioned releases are available, build from source:

```bash
git clone https://github.com/fuergaosi233/terraform-provider-autodl.git
cd terraform-provider-autodl
go build -o ./bin/autodlctl ./cmd/autodlctl
./bin/autodlctl help
```

## Authentication

Get a developer token from AutoDL Console → Account → Settings → Developer
Token. Do not commit it.

```bash
export AUTODL_TOKEN='developer-token-from-the-console'
```

Alternatively, point the CLI at a file readable only by your user:

```bash
install -m 600 /dev/null "$HOME/.config/autodl/token"
export AUTODL_TOKEN_FILE="$HOME/.config/autodl/token"
```

On macOS, Keychain avoids a plaintext token file:

```bash
security add-generic-password -a "$USER" -s autodl-api -w
export AUTODL_TOKEN="$(security find-generic-password -a "$USER" -s autodl-api -w)"
```

## CLI quick start

```bash
autodlctl balance
autodlctl list
autodlctl get pro-xxxxxxxxxxxx
autodlctl ssh-command pro-xxxxxxxxxxxx

# Power-on starts billing.
autodlctl power-on --yes --wait pro-xxxxxxxxxxxx
autodlctl power-off --yes --wait pro-xxxxxxxxxxxx

# AutoDL requires the instance to be stopped before image creation.
autodlctl save-image --name inference-runtime --yes --wait pro-xxxxxxxxxxxx
autodlctl images

# Irreversible: the exact ID must be repeated.
autodlctl release --confirm pro-xxxxxxxxxxxx pro-xxxxxxxxxxxx
```

Read commands accept `--json`. Run `autodlctl help` for the complete command
reference.

Paid creation is intentionally not exposed by `autodlctl`; use Terraform so a
reviewed plan and price ceiling remain part of the workflow.

## Terraform provider

The provider is source-available on GitHub but is not yet published to the
Terraform Registry. Build it locally and configure a temporary development
override:

```bash
go build -o terraform-provider-autodl
```

```hcl
provider_installation {
  dev_overrides {
    "registry.terraform.io/fuergaosi233/autodl" = "/absolute/path/to/terraform-provider-autodl"
  }
  direct {}
}
```

The example in [`examples/pro6000`](examples/pro6000) manages a two-GPU RTX PRO
6000 instance. It defaults to `desired_state = "stopped"` and requires an
explicit raw `max_payg_price` ceiling.

```bash
cd examples/pro6000
cp example.auto.tfvars.example local.auto.tfvars
terraform init
terraform plan
```

AutoDL creates Pro API instances as pay-as-you-go. The API does not expose a
pre-create quote, an availability guarantee, prepaid rental selection, or a
scheduled-shutdown mutation. For prepaid rentals, create the instance in the
console and import it:

```bash
terraform import autodl_pro_instance.inference pro-xxxxxxxxxxxx
```

The resource destroy path powers off, waits for a stopped state, releases, and
then confirms disappearance. The example uses `prevent_destroy = true`; remove
that only in a reviewed change.

## Development

```bash
go test -race ./...
go vet ./...
test -z "$(gofmt -l .)"
```

Tests use mock HTTP servers and do not access a real AutoDL account or create
billable resources.

## License

Apache-2.0. See [LICENSE](LICENSE).
