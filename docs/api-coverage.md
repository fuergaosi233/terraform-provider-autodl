# API coverage

This document describes coverage as of 2026-08-24. The source of truth is the
[official AutoDL Container Instance Pro API documentation](https://www.autodl.com/docs/instance_pro_api/).

## Container Instance Pro API

| Capability | Terraform | `autodlctl` | Notes |
| --- | --- | --- | --- |
| Create instance | Yes | No | Create is deliberately plan-driven and never automatically retried. |
| Instance snapshot | Yes | Yes | Secret response fields are discarded. |
| Instance status | Yes | Yes | Used for lifecycle polling. |
| List instances | No | Yes | Read-only operational inventory. |
| Power on | Yes | Yes | CLI requires `--yes`; billing starts. |
| Power off | Yes | Yes | CLI supports batch operation and waiting. |
| Release instance | Yes | Yes | Terraform stops before release; CLI requires exact-ID confirmation. |
| Save private image | No | Yes | Instance must be stopped. |
| List private images | No | Yes | All pages are collected. |
| Wallet balance | No | Yes | Common account API, not part of the Pro endpoint group. |

Together, the provider and CLI cover all operations documented in the Pro API.
They intentionally expose different operations according to risk: Terraform
owns billable creation and declarative lifecycle; the CLI owns reviewed
operations and read-only inventory.

## Not covered

- Enterprise Elastic Deployment resources, replicas, jobs, scheduling policy,
  monitoring, and stock APIs.
- Public file-storage/NFS switching APIs.
- Browser-only operations such as prepaid-rental selection, renewal, billing
  conversion, timed shutdown configuration, and migration.
- External image import. AutoDL documents private images as snapshots created
  from AutoDL instances.
- An availability or pre-create price data source; the documented Pro API does
  not provide either guarantee.

These boundaries are intentional. New endpoints should be added only when they
are publicly documented and can be tested without leaking credentials or
making destructive actions ambiguous.
