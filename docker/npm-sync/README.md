# NPM Sync on v3

The production image includes the NPM Sync worker. Enable it on the replica after both nodes are running this v3 fork. Stop any previous standalone worker before enabling the embedded worker.

| Replica environment variable | Value |
| --- | --- |
| `NPM_SYNC_ENABLED` | `true` to enable the worker and administration API. |
| `NPM_SYNC_PRIMARY_URL` | Primary admin URL as reached from the replica, such as `https://primary.example.test:10443`. |
| `NPM_SYNC_PRIMARY_USERNAME`, `NPM_SYNC_PRIMARY_PASSWORD` | Credentials for a dedicated administrator account on the primary. |
| `NPM_SYNC_REPLICA_USERNAME`, `NPM_SYNC_REPLICA_PASSWORD` | Credentials for a dedicated administrator account on the replica. The worker uses the replica's local admin API. |
| `NPM_SYNC_WEB_PASSWORD` | Required password for the worker API. Keep port `8080` unpublished and use the NPM administration page. |
| `NPM_SYNC_DRY_RUN` | Defaults to `true`. Review the planned changes before setting it to `false`. |
| `NPM_SYNC_CRON` | Five-field cron expression. Set an empty value for manual runs only. |

Supply secrets through the deployment environment. For a self-signed primary, set `NPM_SYNC_PRIMARY_CA_FILE` to a read-only mount of the primary's public certificate. The certificate must cover the hostname used in the URL. As an alternative, set `NPM_SYNC_PRIMARY_TRUST_ON_FIRST_USE=true` and establish the first connection on a trusted network. The worker checks the hostname and stores the primary's public-key pin under `/data/npm-sync/trust`. An explicit CA file takes precedence.

Sign in to the replica as an administrator and open **NPM Sync** to start a trial run, inspect object results and read or clear the worker logs. The worker preserves upstream-service UUIDs, applies upstream changes before dependent proxy hosts and custom locations, and removes obsolete upstreams after applying host changes. A replica-only host that still uses an upstream prevents its deletion. The embedded worker refuses synchronization when either node reports a major version other than 3.

Review certificate results before depending on HTTPS on the replica. Certificate synchronization depends on the source API providing the certificate material the worker needs.
