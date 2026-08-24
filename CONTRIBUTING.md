# Contributing

Issues and pull requests are welcome. This is an unofficial community project.

Before submitting a change:

```bash
go test -race ./...
go vet ./...
test -z "$(gofmt -l .)"
```

Use mock HTTP servers in tests. Do not run tests against a real account, create
billable instances, or commit captured API responses containing credentials.

For API changes, link the public AutoDL documentation and describe retry,
idempotency, billing, and destructive-action behavior. Create operations must
not be retried unless AutoDL publishes a reliable idempotency mechanism.
