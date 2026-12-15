# syntax=docker/dockerfile:1.7
# Production image for folio-web. Build context: repository root.
# The build output is static files: build on the native arch, whatever the target.
FROM --platform=$BUILDPLATFORM node:24-alpine AS build
RUN npm install -g pnpm@12.29.0
WORKDIR /repo
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml tsconfig.base.json ./
COPY packages/shared/package.json packages/shared/
COPY apps/web/package.json apps/web/
COPY apps/mobile/package.json apps/mobile/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile --filter "@folio/web..."
COPY packages/shared packages/shared
COPY apps/web apps/web
RUN pnpm --filter @folio/web build

# Unprivileged nginx (uid 101) listening on 8080 — serves the SPA with history fallback.
FROM nginxinc/nginx-unprivileged:1.27-alpine
COPY apps/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY apps/web/nginx-security-headers.conf /etc/nginx/snippets/security-headers.conf
COPY --from=build /repo/apps/web/dist /usr/share/nginx/html
EXPOSE 8080
