# NPM Sync on two VMs

Each VM runs one NPM container and stores its data in local volumes. Set `NPM_IMAGE` to the same fork release tag
on both VMs. The image includes the ToYoNiX worker, so Komodo only needs the Compose file and environment variables
to deploy the stack.

To build the image from the repository root, use the version from `.version` so the worker can identify
supported certificate APIs.

```sh
docker build -f docker/Dockerfile --build-arg BUILD_VERSION="$(cat .version)" -t npm-local:upstreams .
```

## Primary VM

Set `PRIMARY_ADMIN_BIND_IP` to the private IP address of the primary VM so the replica can reach its admin API.
Allow the replica VM to reach that address on port 10443 through your firewall. The Compose example includes
`PRIMARY_ADMIN_BIND_IP` in the generated certificate. If `NPM_SYNC_PRIMARY_URL` uses a different hostname or
IP address, set `NPM_ADMIN_TLS_HOST` to that value and redeploy the primary. NPM regenerates the certificate
with the new address while retaining its private key. You can also use an existing trusted HTTPS endpoint
reachable from the replica's worker.

```sh
docker compose -f docker/docker-compose.primary.yml up -d
```

Complete NPM setup and create an account for the worker. NPM Sync is disabled on this VM.

## Replica VM

Set `REPLICA_ADMIN_BIND_IP` to the replica's management address, or use a loopback address and access NPM
through an SSH tunnel. The Compose example includes `REPLICA_ADMIN_BIND_IP` in the generated certificate.
Set `NPM_ADMIN_TLS_HOST` if you open the replica's admin interface using a different hostname or IP address.
Start NPM on the replica with `NPM_SYNC_ENABLED=false` for the initial setup.

```sh
docker compose -f docker/docker-compose.replica.yml up -d replica
```

Complete setup and create a dedicated NPM Sync account. Set the following variables on the replica through
an untracked Compose env file or your deployment environment.

| Variable | Value |
| --- | --- |
| `NPM_SYNC_PRIMARY_URL` | Admin URL of the primary VM as reached from the replica's worker, such as `https://primary.example.test:10443` |
| `NPM_SYNC_PRIMARY_TRUST_ON_FIRST_USE` | Set to `true` to learn the self-signed primary's TLS key automatically on the first connection. Defaults to `false` |
| `NPM_SYNC_PRIMARY_CA_FILE` | Path inside the replica container to the public PEM certificate of the primary, when using a self-signed certificate |
| `NPM_SYNC_PRIMARY_USERNAME`, `NPM_SYNC_PRIMARY_PASSWORD` | Account on the primary |
| `NPM_SYNC_REPLICA_USERNAME`, `NPM_SYNC_REPLICA_PASSWORD` | Account on the replica |
| `NPM_SYNC_WEB_PASSWORD` | Required password for the worker's HTTP API. The NPM backend uses it to read status and start runs |
| `NPM_SYNC_ENABLED` | Starts the embedded worker and enables the integration page. Defaults to `true` in the replica example and to off in NPM itself |
| `NPM_SYNC_CRON` | Five-field cron expression in the replica's `TZ`. Defaults to `0 */12 * * *` (midnight and noon). Use `*/15 * * * *` for every 15 minutes or an empty value for manual runs only |
| `NPM_SYNC_DRY_RUN` | Defaults to `true`. Set to `false` after reviewing the trial run |

For the built-in self-signed HTTPS endpoint, set `NPM_SYNC_PRIMARY_TRUST_ON_FIRST_USE=true` on the replica to
connect without copying a certificate. Make the first connection over a trusted network. On this connection the
replica checks the certificate's hostname and validity and saves the observed public key under
`/data/npm-sync/trust`. Later connections require the same key. The built-in certificate generator keeps that
key during renewal. If you deliberately replace the primary's key, verify the new primary before removing its
stored pin. The worker logs the pin path when a key changes.

To establish trust before the first connection, copy the primary's public `/data/admin-tls/cert.pem` to the
replica VM. Add a read-only mount under the replica service, for example
`/opt/npm-sync/primary.pem:/run/npm-sync-primary.pem:ro`. Then set
`NPM_SYNC_PRIMARY_CA_FILE=/run/npm-sync-primary.pem`. This file takes precedence over automatic trust.
NPM Sync checks the certificate and the hostname or IP
from `NPM_SYNC_PRIMARY_URL`. Update the copy and redeploy the replica when the primary's certificate is replaced.

Set `NPM_SYNC_ENABLED=true` and redeploy the replica in Komodo. With Docker Compose, use:

```sh
docker compose -f docker/docker-compose.replica.yml pull replica
docker compose -f docker/docker-compose.replica.yml up -d replica
```

For an existing deployment, stop the old `npm-sync` container before enabling the embedded worker. Reuse the
replica's data and certificate volumes. The worker connects to the replica through its local admin API.
Open **High Availability → NPM Sync** to start a run from **Dashboard**, filter the last run's results in **Objects**,
or read the worker's buffered **Logs**. In Komodo, worker logs also appear in the replica container's logs.
**Dashboard** shows the active cron schedule and the next automatic run.

Set `NPM_SYNC_ENABLED=false` and redeploy the replica to stop the worker and disable the integration.

The worker accepts NPM instances that report version `1.0.0` or later for certificate sync. Both sides still
need the certificate API endpoints used by the worker. For uploaded custom certificates, NPM versions newer than 2.16.0
withhold private keys from the API. Review the worker's certificate results before depending on HTTPS on the replica.

## Email notifications

Set these variables in the deployment environment of each VM that should send email.
They apply to NPM Sync on the replica and to CARP on each node where `NPM_VRRP_ENABLED=true`.

| Variable | Value |
| --- | --- |
| `NPM_SMTP_HOST` | SMTP server hostname. Leave empty to disable email notifications |
| `NPM_SMTP_PORT` | Defaults to `587`. Set `25` for an SMTP relay listening on port 25 |
| `NPM_SMTP_TLS` | Defaults to `auto`, using implicit TLS on port `465` and requiring STARTTLS on other ports. Use `none` for a trusted relay without TLS and leave the SMTP credentials empty |
| `NPM_SMTP_USERNAME`, `NPM_SMTP_PASSWORD` | Set both if the relay requires SMTP PLAIN authentication over TLS |
| `NPM_EMAIL_FROM` | Sender address accepted by the SMTP server |
| `NPM_EMAIL_TO` | Recipient email address |

NPM Sync attempts one email for each failed scheduled, manual, or startup run, including failed dry runs.
The email includes a summary. Error details remain in the NPM Sync dashboard and logs.
CARP checks the local node every five seconds and mails when the observed state changes, including maintenance,
loss of status and recovery. The first observation establishes the baseline. A failover can produce one email
from each node. A node can report only while its NPM container is running and can reach the SMTP server.

## Upstream synchronization

1. List services on both instances with `GET /api/nginx/upstream-services`.
2. Compare services by `id`. For each missing or changed service, send its settings (omit `id` from the body) to
   `PUT /api/nginx/upstream-services/{id}` on the replica. The endpoint accepts the source UUID for both creates
   and updates.
3. Include the same UUID as `upstream_service_id` on the proxy host or on each custom location that uses the
   service. Each custom location keeps its own Access List, including a custom `/` that takes over the default
   location. Send `null` together with the three forward fields when switching back to a single backend. Skip
   a dependent host when its upstream service update fails. Update both NPM instances before syncing hosts with
   upstream services on custom locations.
4. Remove obsolete services only after reconciling proxy hosts. A service still used by a host returns HTTP
   `409`. In a dry run, report planned operations without sending mutation requests.

For manual validation, create an upstream named `ntfy`, add two reachable backends as primary servers, and
select it as the default destination of a proxy host. Use the same UUID on the replica to verify that a local
host can use the copied service.

## Failover with Keepalived

The [primary](docker-compose.primary.yml) and [replica](docker-compose.replica.yml) stacks each include
`ghcr.io/stefgo/keepalived:latest` under the optional `vrrp` profile. The configuration and helper script are
inline in each Compose file. Use Docker Compose 2.23.1 or later.
Both files use the same `configs:` section and pass the local router ID and base priority through the service environment.

| Setting | Primary | Replica |
| --- | --- | --- |
| `KEEPALIVED_ROUTER_ID` | `NPM_NODE1` | `NPM_NODE2` |
| `VRRP_LOCAL_IP` | Fixed address of the primary VM | Fixed address of the replica VM |
| `VRRP_PEER_IP` | Fixed address of the replica VM | Fixed address of the primary VM |
| `VRRP_PRIORITY` | `150` | `100` |
| `VRRP_INTERFACE` | `ens192` | `ens192` |
| `VRRP_VIRTUAL_IP` | Shared virtual address with CIDR prefix | Same address and prefix as the primary |
| `VRRP_VIRTUAL_ROUTER_ID` | `54` | `54` |

1. On each Linux VM, set `COMPOSE_PROFILES=vrrp`, `NPM_VRRP_ENABLED=true`, the three address variables in
   the table and the same `VRRP_PASSWORD` in the Komodo stack environment. The password must be at most eight
   characters. If you override `KEEPALIVED_ROUTER_ID`, use a distinct name on each VM. Keepalived uses VRRPv2
   with password authentication and preemption enabled.
2. Deploy each stack on its own VM. Allow IP protocol 112 between the fixed addresses. Keep ports 80 and 443
   published on both hosts. Keepalived runs the two TCP checks against each VM's own IP.
3. Verify that the replica serves the expected hosts and certificates after an applied sync. Point client DNS or
   the router's port forwarding for HTTP and HTTPS at the virtual IP. NPM Sync uses the primary VM's fixed
   management address in `NPM_SYNC_PRIMARY_URL`.

### VRRP status and manual failover in NPM

**High Availability → CARP** shows the local Keepalived VRRP role and effective priority. To move the virtual IP
to the replica, open NPM on the primary's fixed management address and select **Disable node**. Keepalived
puts the local VRRP instance into `FAULT`. Verify that the healthy replica reports `MASTER` and serves traffic
through the virtual IP. Maintenance mode persists across container restarts.

While the local role is `MASTER` or `BACKUP`, use **Apply priority** to set a priority from 1 to 254 or
**Restore base priority** to undo the override. Use the higher priority on the healthy node that should hold the
virtual IP when preemption is enabled.

Select **Enable node** from the same management address to rejoin VRRP at the configured base priority. The
primary can take over again when it is healthy and preemption is enabled.

The Keepalived container retains the host networking privileges. NPM accesses the control and status volumes
through its usual container permissions. Traffic failover and the NPM Sync direction are independent.

## Updating the embedded worker

Enable the [Renovate app](https://github.com/apps/renovate) for the fork. The repository's Renovate configuration
opens update PRs for the pinned ToYoNiX commit in `docker/Dockerfile`. The **Build and test NPM Sync** PR check
applies the fork's patch and runs the Go tests. Review the changes and test a sync on the replica before releasing
a new image. Updates are merged manually.
