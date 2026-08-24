# Security policy

## Reporting a vulnerability

Do not open a public issue containing an AutoDL token, instance password,
Jupyter token, private SSH key, or live service URL with embedded credentials.

Use GitHub's private vulnerability reporting for this repository. Revoke any
credential that may have been exposed before sending a report.

## Credential handling

- Prefer `AUTODL_TOKEN` from a secret manager or an ephemeral environment.
- If `AUTODL_TOKEN_FILE` is used, the CLI requires owner-only permissions.
- Do not commit `.env`, `.tfvars`, Terraform plans/state, or command output that
  may contain credentials.
- Terraform state is designed to omit AutoDL snapshot password and Jupyter
  token fields. Treat state as sensitive regardless.

No maintainer will ask for your raw AutoDL token in an issue or pull request.
