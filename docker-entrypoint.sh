#!/bin/sh
# Optional proxy for the whole container.
# PROXY_URL expands into standard variables read by the bot and any
# other processes inside the container. If HTTPS_PROXY/HTTP_PROXY are set explicitly — they take precedence.
set -e
if [ -n "$PROXY_URL" ]; then
  : "${HTTP_PROXY:=$PROXY_URL}"
  : "${HTTPS_PROXY:=$PROXY_URL}"
  : "${ALL_PROXY:=$PROXY_URL}"
  export HTTP_PROXY HTTPS_PROXY ALL_PROXY
  export http_proxy="$HTTP_PROXY" https_proxy="$HTTPS_PROXY" all_proxy="$ALL_PROXY"
fi
: "${NO_PROXY:=localhost,127.0.0.1,::1}"
export NO_PROXY no_proxy="$NO_PROXY"
exec /app/engbot "$@"