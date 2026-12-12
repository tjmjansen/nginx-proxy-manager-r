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
Allow the replica VM to reach that address and admin port through your firewall. The example uses port 81.
You can also use an existing HTTPS endpoint reachable from the replica's worker.

```sh
docker compose -f docker/docker-compose.primary.yml up -d
```

Complete NPM setup and create an account for the worker. NPM Sync is disabled on this VM.

## Replica VM

Start NPM on the replica with `NPM_SYNC_ENABLED=false` for the initial setup.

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
| `NPM_SYNC_WEB_PASSWORD` | Required password for the worker's HTTP API. The NPM backend uses it to read status and start runs |
| `NPM_SYNC_ENABLED` | Starts the embedded worker and enables the integration page. Defaults to `true` in the replica example and to off in NPM itself |
| `NPM_SYNC_DRY_RUN` | Defaults to `true`. Set to `false` after reviewing the trial run |

Set `NPM_SYNC_ENABLED=true` and redeploy the replica in Komodo. With Docker Compose, use:

```sh
docker compose -f docker/docker-compose.replica.yml pull replica
docker compose -f docker/docker-compose.replica.yml up -d replica
```

For an existing deployment, stop the old `npm-sync` container before enabling the embedded worker. Reuse the
replica's data and certificate volumes. The worker connects to the replica through its local admin API.
Use **Settings → NPM Sync** to start a run from **Dashboard**, filter the last run's results in **Objects**,
or read the worker's buffered **Logs**. In Komodo, worker logs also appear in the replica container's logs.

Set `NPM_SYNC_ENABLED=false` and redeploy the replica to stop the worker and disable the integration.

The worker accepts NPM instances that report version `1.0.0` or later for certificate sync. Both sides still
need the certificate API endpoints used by the worker. For uploaded custom certificates, NPM versions newer than 2.16.0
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
