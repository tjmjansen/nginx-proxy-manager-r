# Nginx Proxy Manager R

> **Fork update**
>
> The Docker build now compiles the admin frontend inside the image build. GitHub Releases publish the fork image to Docker Hub. This fork also adds reusable Upstream Services and one-way NPM Sync for a primary and a replica on separate VMs.

This is the [tjmjansen fork](https://github.com/tjmjansen/nginx-proxy-manager-r) of [Nginx Proxy Manager](https://github.com/NginxProxyManager/nginx-proxy-manager). It retains the upstream web interface for reverse proxying, TLS termination, access lists, streams, and user permissions.

- [Docker Hub image](https://hub.docker.com/r/tjmjansen/nginx-proxy-manager-r)
- [GitHub releases](https://github.com/tjmjansen/nginx-proxy-manager-r/releases)
- [Report a fork issue](https://github.com/tjmjansen/nginx-proxy-manager-r/issues)

## Quick setup

Install Docker with Compose and save this example as `compose.yml`.

```yaml
services:
  app:
    image: tjmjansen/nginx-proxy-manager-r:latest
    restart: unless-stopped
    ports:
      - "80:80"
      - "81:81"
      - "443:443"
    volumes:
      - ./data:/data
      - ./letsencrypt:/etc/letsencrypt
```

Run `docker compose up -d`, then open the admin interface on port `81`. Use a specific [release tag](https://github.com/tjmjansen/nginx-proxy-manager-r/releases) in place of `latest` to pin the image version. The fork publishes images for `linux/amd64` and `linux/arm64`.

## Fork features

- **Upstream Services.** Configure multiple servers, optional backup servers, timeouts, and retry conditions under **Hosts → Upstream Services**. Select the service as the default destination of a Proxy Host.
- **NPM Sync.** The fork image includes the [ToYoNiX worker](https://github.com/ToYoNiX/nginx-proxy-manager-sync). On the replica, it pulls configuration from the primary and syncs upstream services before dependent hosts. Open **High Availability → NPM Sync** to view and start runs.
- **Separate VMs.** Use the [primary Compose example](docker/docker-compose.primary.yml) on VM 1 and the [replica Compose example](docker/docker-compose.replica.yml) on VM 2. Set `NPM_IMAGE` to the same fork release tag on both VMs and point the replica worker at VM 1 using `NPM_SYNC_PRIMARY_URL`. `NPM_SYNC_ENABLED` controls the NPM integration. The [replica setup guide](docker/replica.md) covers the worker, accounts, and trial runs.
- **Keepalived failover.** A shared virtual IP can move between the two VMs when the active NPM instance becomes unhealthy. Open **High Availability → CARP** to see the local VRRP role and put the node into maintenance mode. See the [Keepalived setup](docker/replica.md#failover-with-keepalived).

## Building and releasing the fork

Build the image from the root of this repository. The Dockerfile compiles the locale files and builds the frontend as part of this command.

```sh
docker build -f docker/Dockerfile --build-arg BUILD_VERSION="$(cat .version)" -t npm-local:upstreams .
```

The [release workflow](.github/workflows/release-image.yml) runs when a GitHub Release is published. It tests the frontend, then publishes `tjmjansen/nginx-proxy-manager-r` with the GitHub release tag. Stable releases also publish `latest`. Configure a Docker Hub token with write access as the GitHub Actions secret `DOCKERHUB_TOKEN` before publishing a release.

## Upstream project

The original Nginx Proxy Manager project maintains the [general setup documentation](https://nginxproxymanager.com/setup/), [screenshots](https://nginxproxymanager.com/screenshots/), and [community discussions](https://github.com/NginxProxyManager/nginx-proxy-manager/discussions). See the [upstream contributors](https://github.com/NginxProxyManager/nginx-proxy-manager/graphs/contributors) for the people behind the original project.
