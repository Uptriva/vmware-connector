# vmware-connector

Read-only VMware vSphere bridge to Uptriva, webhooks and Prometheus — host, VM and datastore state from one static binary, outbound-only, nothing installed on any ESXi host or vCenter.

## What it does

The connector polls the vSphere REST API (vCenter 7.0U2 or later) on any host that can reach it — a management VM, a Raspberry Pi, a container host — and turns inventory into three things:

- **Inventory** — every ESXi host with connection and power state, every VM with power state, CPU and memory configuration, every datastore with capacity and free space. In Uptriva each item lands in the Connection Hub, one click away from its own monitor.
- **Metrics** — host reachability, VM power state, datastore capacity and free space percent, because the datastore that fills up at 3 AM pages nobody by itself.
- **Events** — state transitions detected between polls: a VM that powered off, a host that disconnected, a datastore that slipped under ten percent free, objects appearing or vanishing.

## Quick start

```sh
cat > config.yaml <<'YAML'
vsphere:
  url: https://vcenter.example.com
  username: "$VSPHERE_USERNAME"
  password: "$VSPHERE_PASSWORD"
outputs:
  prometheus:
    enabled: true
    listen: ":9100"
YAML

docker run -d --name vmware-connector \
  -e VSPHERE_USERNAME -e VSPHERE_PASSWORD \
  -v "$PWD/config.yaml:/etc/vmware-connector/config.yaml:ro" \
  -p 9100:9100 \
  ghcr.io/uptriva/vmware-connector:latest
```

Or grab a static binary from the releases page and run `vmware-connector -config config.yaml`. No runtime dependencies, CGO-free.

## vSphere permissions

Create a read-only user in vCenter — the built-in **Read-only** role covers everything this connector reads: host and VM inventory, power states, datastore capacity. Authentication is username/password against `POST /api/session`; the resulting session token is cached and re-authenticated on expiry. There is no write path.

Self-signed lab certificates can be tolerated with `insecure_skip_verify: true` — the connector logs that loudly at startup.

## Outputs

All three outputs can be active at once.

| Output | Purpose |
|---|---|
| `outputs.uptriva` | Pushes inventory and events to Uptriva's Connection Hub (`/api/v1/uptime/ingest/*`). Create a VMware connection in the hub, paste its ingest token as `token`. |
| `outputs.webhook` | Posts every batch as one JSON document (`metrics`, `events`, `inventory`) to any HTTPS endpoint, with configurable headers. |
| `outputs.prometheus` | Serves `/metrics` and `/healthz` on the configured listen address — scrape it like any exporter. |

Metrics are emitted to the webhook and Prometheus outputs. Uptriva derives monitor state from inventory and events directly.

## Self-update

The connector watches its own GitHub releases and updates itself in place: it downloads the binary for its platform, verifies it against the release `checksums.txt`, swaps it atomically next to the running binary (keeping a `.bak` rollback copy) and restarts. If the new binary fails to start twice in a row the previous one is restored automatically.

Binary installs self-update directly on disk — use the systemd unit in [deploy/](deploy/), which runs the binary from a connector-writable `/opt/vmware-connector/` and restarts on clean exits so the post-update process comes up. Docker deployments restart the same way through `restart: unless-stopped`; the image itself is only refreshed on re-pull, so pin tags deliberately. Set `update.enabled: false` to pin a version.

## Collected metrics

| Metric | Labels | Meaning |
|---|---|---|
| `vmware_host_connected` | host | 1 when the host connection state is `connected` |
| `vmware_host_powered_on` | host | 1 when the host power state is `powered_on` |
| `vmware_vm_powered_on` | vm, mo_ref | 1 when the VM power state is `powered_on` |
| `vmware_vm_cpu_count` | vm, mo_ref | Configured vCPU count |
| `vmware_vm_memory_bytes` | vm, mo_ref | Configured memory |
| `vmware_datastore_capacity_bytes` | datastore | Datastore capacity |
| `vmware_datastore_free_bytes` | datastore | Datastore free space |
| `vmware_datastore_free_percent` | datastore | Free space as a percentage of capacity |

CPU and memory figures are configuration values, not live usage — the vSphere REST API does not expose performance counters. What you get is the state surface that matters for alerting: what exists, whether it is on, and how full the disks are.

## Security posture

- **Read-only** — the connector only ever issues GET requests against the vSphere API beyond the session login itself.
- **Outbound-only** — no listener except the optional Prometheus endpoint, which you can disable.
- **Credential hygiene** — `username`/`password` support `$ENV_VAR` expansion so secrets stay out of the file; the Uptriva output refuses plaintext-HTTP endpoints outside localhost rather than leak the bearer token.
- Runs as an unprivileged user in the container image; no host mounts required.

## Configuration

See [config.example.yaml](config.example.yaml) for every knob. Intervals are per collector, so inventory can walk every five minutes while state metrics poll every minute.

## License

MIT — see [LICENSE](LICENSE).
