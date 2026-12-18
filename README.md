# up-actual

[![CI](https://github.com/yashafromrussia/up-actual/actions/workflows/ci.yml/badge.svg)](https://github.com/yashafromrussia/up-actual/actions/workflows/ci.yml)

A lightweight, pure-Go (`CGO_ENABLED=0`) CLI and container image that syncs transactions from **Up Bank** (Australia) into a self-hosted **Actual Budget** server—powered by [`actual-go`](https://github.com/yashafromrussia/actual-go).

## Features

- **Native E2EE & Rules**: Decrypts E2E-encrypted Actual budgets, runs Actual’s rules engine (`pre` → default → `post`) on imported transactions, and pushes encrypted CRDT updates directly to `actual-server`.
- **HELD → SETTLED Tracking**: Imports `HELD` transactions immediately as uncleared (`cleared: false`) and flips them to `cleared: true` once `SETTLED` (no duplicates, matched by Up’s stable transaction UUID).
- **Explicit Account Mapping**: Maps Up Bank account IDs or display names to Actual Budget account IDs or names via `ACCOUNT_MAPPING` JSON or a mounted `ACCOUNT_MAPPING_FILE`.
- **Kubernetes CronJob Ready**: Tiny `distroless/static:nonroot` multi-arch (`linux/amd64`, `linux/arm64`) image on `ghcr.io/yashafromrussia/up-actual`, structured JSON logs (`slog`), and `--list-accounts` / `--dry-run` helpers.

## Environment Variables

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `UP_API_TOKEN` | Yes | — | Up Bank Personal Access Token (Up app → *Data sharing → Personal Access Token*) |
| `ACTUAL_SERVER_URL` | Yes | — | Actual server URL (e.g. `http://actual.actual.svc.cluster.local:5006`) |
| `ACTUAL_PASSWORD` | Yes* | — | Actual server password (*or provide `ACTUAL_TOKEN`) |
| `ACTUAL_SYNC_ID` | Yes | — | Budget Sync ID (Actual *Settings → Advanced → Sync ID*), File ID, or unique name |
| `ACTUAL_ENCRYPTION_PASSWORD` | If E2EE | — | End-to-end encryption password for encrypted budgets |
| `ACCOUNT_MAPPING` | Yes* | — | JSON object mapping Up account ID or Display Name → Actual account ID or Name (*optional if `SYNC_ALL_ACCOUNTS=true` or `ACCOUNT_MAPPING_FILE` is set) |
| `ACCOUNT_MAPPING_FILE` | No | — | Path to a JSON file containing the account mapping (ideal for a Kubernetes `ConfigMap`) |
| `SYNC_ALL_ACCOUNTS` | No | `false` | Sync every active Up Bank account (uses `ACCOUNT_MAPPING` as overrides, matches remaining accounts by Display Name) |
| `AUTO_CREATE_ACCOUNTS` | No | `false` | Automatically create missing target accounts in Actual Budget on the fly (never deletes or closes existing accounts) |
| `UP_LOOKBACK_DAYS` | No | `14` | Days of Up Bank history to fetch (`0` = all history) |
| `UP_INCLUDE_HELD` | No | `true` | Import `HELD` transactions as uncleared and update them when `SETTLED` |
| `ACTUAL_DATA_DIR` | No | temp dir | Optional persistent directory for caching `db.sqlite` across runs |
| `DRY_RUN` | No | `false` | Fetch and map transactions without committing to Actual |
| `LOG_LEVEL` | No | `info` | `debug`, `info`, `warn`, or `error` |

## Discovering Account Names & IDs

Run with `--list-accounts` to print both your Up Bank accounts and Actual Budget accounts side-by-side:

```bash
UP_API_TOKEN="up:yeah:..." \
ACTUAL_SERVER_URL="https://actual.example.com" \
ACTUAL_PASSWORD="..." \
ACTUAL_ENCRYPTION_PASSWORD="..." \
ACTUAL_SYNC_ID="..." \
go run ./cmd/up-actual --list-accounts
```

Then build your mapping JSON (using either display names or UUIDs):

```json
{
  "Spending": "Up Everyday",
  "Emergency": "Emergency Fund"
}
```

## Kubernetes CronJob Example

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: up-actual-sync
  namespace: actual
spec:
  schedule: "0 20 * * *" # Daily at 07:00 AEDT (20:00 UTC)
  concurrencyPolicy: Forbid
  jobTemplate:
    spec:
      backoffLimit: 2
      template:
        spec:
          restartPolicy: OnFailure
          containers:
            - name: up-actual
              image: ghcr.io/yashafromrussia/up-actual:v0.1.0
              env:
                - name: ACTUAL_SERVER_URL
                  value: http://actual.actual.svc.cluster.local:5006
                - name: ACCOUNT_MAPPING_FILE
                  value: /config/accounts.json
                - name: UP_LOOKBACK_DAYS
                  value: "14"
              envFrom:
                - secretRef:
                    name: up-actual-secrets
              volumeMounts:
                - name: mapping
                  mountPath: /config
                  readOnly: true
          volumes:
            - name: mapping
              configMap:
                name: up-actual-mapping
```

## License

[MIT](LICENSE)
