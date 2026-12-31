#!/bin/sh
# Writes /config.js, the runtime config index.html loads before the app
# (src/lib/flags.ts reads it), from the container environment. The nginx
# image's entrypoint runs this before nginx starts. The dev and preview
# servers render the same script in vite-plugins/runtimeConfig.ts; keep the
# two in step.
#
# UNLEASH_FRONTEND_TOKEN: a frontend-scoped Unleash token (never an admin or
# backend token). Empty or unset leaves every feature flag at its default.
#
# The output lives under /var/cache/nginx, which nginx needs writable anyway,
# so this also works on a read-only root filesystem.
set -eu

out_dir=/var/cache/nginx/runtime-config
token=$(printf '%s' "${UNLEASH_FRONTEND_TOKEN:-}" | tr -d '[:space:]')

# Only token characters, so the value can go into the script verbatim.
case "$token" in
  *[!A-Za-z0-9:._*-]*)
    echo "$0: UNLEASH_FRONTEND_TOKEN has unexpected characters; feature flags stay at their defaults" >&2
    token=
    ;;
esac
if [ -z "$token" ]; then
  echo "$0: no UNLEASH_FRONTEND_TOKEN; feature flags stay at their defaults" >&2
fi

mkdir -p "$out_dir"
printf 'window.__RECESS_CONFIG__ = {"unleashFrontendToken":"%s"};\n' "$token" > "$out_dir/config.js.tmp"
mv "$out_dir/config.js.tmp" "$out_dir/config.js"
