# Existing community tools

Several non-official AutoDL clients already exist. Choose one based on the
workflow rather than assuming this repository is the universal client.

| Project | Best fit | Notable capabilities |
| --- | --- | --- |
| [Minato-Aqukin/AutoDL-cli](https://github.com/Minato-Aqukin/AutoDL-cli) | Agent-driven and interactive workflows | TypeScript CLI, TUI, MCP server, SDK, SSH/SFTP, TTL and idle guards. |
| [qkunio/autodl-cli](https://github.com/qkunio/autodl-cli) | TypeScript automation and raw API access | SDK, Pro lifecycle, images, file-storage switching, generic request command. |
| [neardws/autodl-cli](https://github.com/neardws/autodl-cli) | Python users | PyPI package, Pro lifecycle, balance, JSON output. |
| [Raymond1800/autodl-cli](https://github.com/Raymond1800/autodl-cli) | Rust users | crates.io package covering the seven core application-instance endpoints. |

This repository is differentiated by declarative Terraform lifecycle,
importable state, a post-create price guard, fail-closed release behavior, and
secret-free Terraform state. Its companion CLI is intentionally smaller and
safety-oriented.

All projects listed here are community projects unless their maintainers state
otherwise. Review their code and credential model before use.
