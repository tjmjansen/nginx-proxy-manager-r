#!/command/with-contenv bash
# shellcheck shell=bash

set -e

log_info 'Admin Port ...'

PRODFILE="/etc/nginx/conf.d/production.conf"
admin_scheme=http
admin_default_port=81
admin_ssl=
admin_tls_config=

# The development image uses dev.conf and keeps its HTTP listener.
if [ -f "$PRODFILE.template" ] && [ "${NPM_ADMIN_HTTPS:-true}" != false ]; then
	admin_scheme=https
	admin_default_port=10443
	admin_ssl=ssl
	admin_tls_config='include /etc/nginx/conf.d/include/admin-tls.conf;'
	s6-setuidgid "$PUID:$PGID" bash /usr/bin/npm-admin-certificate
fi

NPM_ADMIN_PORT="${NPM_ADMIN_PORT:-$admin_default_port}"
if ! [[ "$NPM_ADMIN_PORT" =~ ^[1-9][0-9]{0,4}$ ]] || [ "$NPM_ADMIN_PORT" -gt 65535 ]; then
	echo "WARNING: Invalid NPM_ADMIN_PORT. Defaulting to $admin_default_port" >&2
	NPM_ADMIN_PORT="$admin_default_port"
fi
printf '%s' "$admin_scheme://127.0.0.1:$NPM_ADMIN_PORT" > /var/run/s6/container_environment/NPM_ADMIN_URL

# A new secret on every start. The admin nginx sends it with X-NPM-Peer-Addr, and the backend
# only trusts that header when the secret matches, so a proxy host or stream forwarding to the
# backend port can't pass a forged one through.
NPM_PEER_SECRET="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
if [ "${#NPM_PEER_SECRET}" -ne 64 ]; then
	log_fatal "Failed to generate the backend peer secret"
fi

SED_REGEX="s|\{\{NPM_ADMIN_PORT\}\}|$NPM_ADMIN_PORT|g;s|\{\{NPM_ADMIN_SSL\}\}|$admin_ssl|g;s|\{\{NPM_ADMIN_TLS_CONFIG\}\}|$admin_tls_config|g;s|\{\{NPM_PEER_SECRET\}\}|$NPM_PEER_SECRET|g"

if is_mounted "$PRODFILE"; then
	echo "WARNING: skipping ${PRODFILE} — mounted file" >&2
elif [ -f "$PRODFILE.template" ]; then
	if sed -E "$SED_REGEX" "$PRODFILE.template" > "$PRODFILE" && [ -s "$PRODFILE" ]; then
		# success
		log_info "Generated ${PRODFILE} from template"
		# Hand the secret to the backend; with-contenv loads this directory into its environment
		printf '%s' "$NPM_PEER_SECRET" > /var/run/s6/container_environment/NPM_PEER_SECRET
	else
		log_fatal "Failed to generate ${PRODFILE} from template"
	fi
fi
