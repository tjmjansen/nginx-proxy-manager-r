# syntax=docker/dockerfile:1
# This is a Dockerfile intended to be built using `docker buildx`
# for multi-arch support. Building with `docker build` may have unexpected results.

ARG BASE_IMAGE=nginxproxymanager/nginx-full:certbot-node

FROM --platform=$BUILDPLATFORM $BASE_IMAGE AS frontend-build
WORKDIR /app/frontend
ENV CI=true NODE_OPTIONS="--openssl-legacy-provider"
COPY frontend/package.json frontend/yarn.lock ./
RUN yarn install --frozen-lockfile --production=false
COPY frontend/ ./
RUN yarn locale-compile && yarn build && test -f dist/index.html

FROM frontend-build AS frontend-test
RUN yarn lint && yarn vitest run --no-color

# The pinned ToYoNiX source requires Go 1.27.3 or later.
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS npm-sync-build
WORKDIR /src
ADD https://github.com/ToYoNiX/nginx-proxy-manager-sync.git#7ef59fdc8039beca047fa8c759295df3b00dfc2c /src/
COPY docker/npm-sync/upstream-services.patch /tmp/upstream-services.patch
RUN git apply --recount /tmp/upstream-services.patch
COPY docker/npm-sync/failure_email.go docker/npm-sync/failure_email_test.go cmd/npm-sync/
COPY docker/npm-sync/upstream_client.go internal/npm/upstream_service.go
COPY docker/npm-sync/primary_trust.go docker/npm-sync/primary_trust_test.go internal/npm/
COPY docker/npm-sync/upstream_sync.go docker/npm-sync/upstream_sync_test.go internal/sync/
RUN go test ./...
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -o /npm-sync ./cmd/npm-sync

FROM nginxproxymanager/testca AS testca
FROM $BASE_IMAGE

ARG TARGETPLATFORM
ARG BUILD_VERSION
ARG BUILD_COMMIT
ARG BUILD_DATE

# See: https://github.com/just-containers/s6-overlay/blob/master/README.md
ENV SUPPRESS_NO_CONFIG_WARNING=1 \
	S6_BEHAVIOUR_IF_STAGE2_FAILS=1 \
	S6_CMD_WAIT_FOR_SERVICES_MAXTIME=0 \
	S6_FIX_ATTRS_HIDDEN=1 \
	S6_KILL_FINISH_MAXTIME=10000 \
	S6_VERBOSITY=1 \
	NODE_ENV=production \
	NPM_BUILD_VERSION="${BUILD_VERSION}" \
	NPM_BUILD_COMMIT="${BUILD_COMMIT}" \
	NPM_BUILD_DATE="${BUILD_DATE}" \
	NODE_OPTIONS="--openssl-legacy-provider"

RUN echo "fs.file-max = 65535" > /etc/sysctl.conf \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends jq logrotate openssl \
	&& apt-get clean \
	&& rm -rf /var/lib/apt/lists/*

# s6 overlay
COPY docker/scripts/install-s6 /tmp/install-s6
RUN /tmp/install-s6 "${TARGETPLATFORM}" && rm -f /tmp/install-s6

EXPOSE 80 443 10443

COPY backend       /app
COPY --from=frontend-build /app/frontend/dist/ /app/frontend/
COPY docker/rootfs /
COPY --from=npm-sync-build /npm-sync /usr/local/bin/npm-sync
COPY --from=npm-sync-build /src/LICENSE /usr/share/doc/npm-sync/LICENSE
COPY docker/npm-sync/service/ /etc/s6-overlay/s6-rc.d/npm-sync/
RUN chmod 755 /etc/s6-overlay/s6-rc.d/npm-sync/run \
	&& touch /etc/s6-overlay/s6-rc.d/user/contents.d/npm-sync

# Copy test CA cert for use in container and add to trusted certs from a self-signed CA
COPY --from=testca /home/step/certs/root_ca.crt /etc/ssl/certs/NginxProxyManager.crt
WORKDIR /etc/ssl/certs
RUN ln -s NginxProxyManager.crt 1d0e3f10.0 && update-ca-certificates

WORKDIR /app
RUN yarn install \
	&& yarn cache clean

# Remove frontend service not required for prod, dev nginx config as well
RUN rm -rf /etc/s6-overlay/s6-rc.d/user/contents.d/frontend /etc/nginx/conf.d/dev.conf \
	&& chmod 644 /etc/logrotate.d/nginx-proxy-manager

VOLUME [ "/data" ]
ENTRYPOINT [ "/init" ]

LABEL org.label-schema.schema-version="1.0" \
	org.label-schema.license="MIT" \
	org.label-schema.name="nginx-proxy-manager" \
	org.label-schema.description="Docker container for managing Nginx proxy hosts with a simple, powerful interface " \
	org.label-schema.url="https://github.com/jc21/nginx-proxy-manager" \
	org.label-schema.vcs-url="https://github.com/jc21/nginx-proxy-manager.git" \
	org.label-schema.cmd="docker run --rm -ti jc21/nginx-proxy-manager:latest"
