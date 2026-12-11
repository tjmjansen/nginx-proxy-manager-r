# NPM Sync on two VMs

Each VM runs its own Compose project and stores its data in local volumes. Use the same NPM image built from
this checkout on both VMs. Build it on each VM or distribute the image and set `NPM_IMAGE` to its tag.

To build the image from the repository root, use the version from `.version` so the worker can identify
supported certificate APIs.

```sh
./scripts/ci/frontend-build
docker build -f docker/Dockerfile --build-arg BUILD_VERSION="$(cat .version)" -t npm-local:upstreams .
```

## Primary VM

Set `PRIMARY_ADMIN_BIND_IP` to the private IP address of the primary VM so the replica can reach its admin API.
Allow the replica VM to reach that address and admin port through your firewall. The example uses port 81.
You can also use an existing HTTPS endpoint reachable from the replica's worker.

```sh
docker compose -f docker/docker-compose.primary.yml up -d
```

Complete NPM setup and create an account for the worker. NPM Sync is disabled on this VM.

## Replica VM

Start NPM on the replica before starting the worker.

```sh
docker compose -f docker/docker-compose.replica.yml up -d replica
```

The replica admin port binds to loopback by default. Use an SSH tunnel to reach it, or set
`REPLICA_ADMIN_BIND_IP` to the replica's management address. Complete setup and create a dedicated NPM Sync
account. Set the following variables on the replica through an untracked Compose env file or your deployment
environment.

| Variable | Value |
| --- | --- |
| `NPM_SYNC_PRIMARY_URL` | Admin URL of the primary VM as reached from the replica's worker, such as `http://192.0.2.10:81` |
| `NPM_SYNC_PRIMARY_USERNAME`, `NPM_SYNC_PRIMARY_PASSWORD` | Account on the primary |
| `NPM_SYNC_REPLICA_USERNAME`, `NPM_SYNC_REPLICA_PASSWORD` | Account on the replica |
| `NPM_SYNC_WEB_PASSWORD` | Password for the worker dashboard and its status API |
| `NPM_SYNC_ENABLED` | Enables the NPM integration. Defaults to `true` in the replica example and to off in NPM itself |
| `NPM_SYNC_DASHBOARD_URL` | Optional URL for opening the worker dashboard from a browser |
| `NPM_SYNC_DRY_RUN` | Defaults to `true`. Set to `false` after reviewing the trial run |

```sh
docker compose -f docker/docker-compose.replica.yml --profile sync up -d --build
```

Use **Settings → NPM Sync** on the replica to check the last run, start a run, or open the worker dashboard.
The Compose build pins the ToYoNiX source and applies the upstream-service changes from `docker/npm-sync`.
Start with the dry run to review the intended changes before enabling writes.

Set `NPM_SYNC_ENABLED=false` and recreate the replica container to disable the NPM integration. The worker's
schedule is independent. To stop scheduled syncs as well, run this on the replica VM.

```sh
docker compose -f docker/docker-compose.replica.yml --profile sync stop npm-sync
```

ToYoNiX can copy Let's Encrypt certificates. For uploaded custom certificates, NPM versions newer than 2.16.0
withhold private keys from the API. Review the worker's certificate results before depending on HTTPS on the replica.

## Upstream synchronization

1. List services on both instances with `GET /api/nginx/upstream-services`.
2. Compare services by `id`. For each missing or changed service, send its settings (omit `id` from the body) to
   `PUT /api/nginx/upstream-services/{id}` on the replica. The endpoint accepts the source UUID for both creates
   and updates.
3. Include the same UUID as `upstream_service_id` when creating or updating a dependent proxy host. Send
   `null` together with the three forward fields when switching back to a single backend. Skip a dependent host
   when its upstream service update fails.
4. Remove obsolete services only after reconciling proxy hosts. A service still used by a host returns HTTP
   `409`. In a dry run, report planned operations without sending mutation requests.

For manual validation, create an upstream named `ntfy`, add `10.3.0.10:6003` and `10.3.0.11:6003` as primary
servers, and select it as the default destination of a proxy host. Use the same UUID on the replica to verify
that a local host can use the copied service.
