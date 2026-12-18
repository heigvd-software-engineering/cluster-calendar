# Cluster calendar

Books servers out of the cluster.

## Run locally

```powershell
$env:SERVERS = "server-1,server-2,server-3"
$env:USERS = "alice,bob,carol"
$env:IMAGES = "debian-13,ubuntu-26.04"
go run .
```

Open <http://localhost:8080>

## Settings

| Variable | Value |
|---|---|
| `SERVERS` | Node names, comma-separated. |
| `USERS` | Who can book, comma-separated. |
| `IMAGES` | Images to choose from, comma-separated. |

Bookings are saved in `/data`: mount a volume there.

## Install

```bash
helm install cluster-calendar https://github.com/heigvd-software-engineering/cluster-calendar/releases/download/v<version>/cluster-calendar-<version>.tgz -n <namespace> -f values.yaml
```

Settings: [`chart/values.yaml`](chart/values.yaml)

## Test

```bash
go test ./...
```

## Release

```bash
git tag v0.1.0
git push origin v0.1.0
```

Publishes the image `ghcr.io/heigvd-software-engineering/cluster-calendar:0.1.0` and the chart.
