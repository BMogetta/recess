# Builder runs on the native build host; output is static assets,
# arch-independent, so no cross-compile flags needed beyond pinning.
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS builder
WORKDIR /app
COPY package*.json ./
# npm's download cache survives in the builder between builds, so a lockfile
# change only fetches the packages that changed. node_modules stays in the layer.
RUN --mount=type=cache,id=recess-npm,target=/root/.npm npm ci --prefer-offline --no-audit --no-fund
COPY . .
ARG VITE_TEST_MODE=false
ENV VITE_TEST_MODE=$VITE_TEST_MODE
# Version shown by VersionBadge. vite.config.ts reads VITE_APP_VERSION and
# falls back to git, which the build context does not have, so pass it:
# release.yml sends the release tag, the Makefile a git-derived version.
# Empty means "not provided"; the bundle then shows "unknown".
ARG VITE_APP_VERSION=
ENV VITE_APP_VERSION=$VITE_APP_VERSION
RUN npm run build
# Pre-compress the hashed JS and CSS next to the originals (-k keeps them for
# clients without gzip); nginx serves the .gz copies with gzip_static.
RUN find dist/assets -type f \( -name '*.js' -o -name '*.css' \) -exec gzip -9 -k {} +

FROM nginx:alpine@sha256:25a0ee122bb000ec1286aa01f6dd34c8e01fb1a2c730e723398c513093cdc2c8
# The base digest lags Alpine security fixes; upgrade so Trivy sees patched packages.
RUN apk --no-cache upgrade && \
    mkdir -p /var/cache/nginx/client_temp /var/cache/nginx/proxy_temp \
             /var/cache/nginx/fastcgi_temp /var/cache/nginx/uwsgi_temp \
             /var/cache/nginx/scgi_temp && \
    chown -R nginx:nginx /var/cache/nginx /run /var/run
COPY --from=builder /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
# Writes /config.js (runtime config) from UNLEASH_FRONTEND_TOKEN at container
# start; see the script. The base image's entrypoint runs it before nginx.
COPY --chmod=0755 docker-entrypoint.d/40-runtime-config.sh /docker-entrypoint.d/40-runtime-config.sh
EXPOSE 3000
USER nginx
