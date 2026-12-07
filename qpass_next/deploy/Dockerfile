FROM node:22.23.2-alpine AS base
WORKDIR /app
RUN npm install --global pnpm@10.15.0

FROM base AS pruner
ARG APP_NAME=admin
COPY . .
RUN pnpm dlx turbo@2.11.13 prune "@qms/${APP_NAME}" --docker

FROM base AS builder
ARG APP_NAME=admin
ARG NEXT_PUBLIC_WS_URL
ENV NEXT_PUBLIC_WS_URL=${NEXT_PUBLIC_WS_URL}
ENV NEXT_TELEMETRY_DISABLED=1
COPY --from=pruner /app/out/json/ ./
RUN --mount=type=cache,id=qpass-pnpm-store,target=/pnpm/store,sharing=locked \
    pnpm install --frozen-lockfile --store-dir /pnpm/store --package-import-method=copy \
    --network-concurrency=12 --fetch-retries=5 --fetch-timeout=120000
COPY --from=pruner /app/out/full/ ./
RUN pnpm exec turbo run build --filter="@qms/${APP_NAME}"

FROM node:22.23.2-alpine AS runner
ARG APP_NAME=admin
WORKDIR /app
ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1
ENV HOSTNAME=0.0.0.0
ENV PORT=3000
ENV APP_ENTRY=apps/${APP_NAME}/server.js
COPY --from=builder --chown=node:node /app/apps/${APP_NAME}/.next/standalone/ ./
COPY --from=builder --chown=node:node /app/apps/${APP_NAME}/.next/static/ ./apps/${APP_NAME}/.next/static/
COPY --from=builder --chown=node:node /app/apps/${APP_NAME}/public/ ./apps/${APP_NAME}/public/
USER node
EXPOSE 3000
CMD ["sh", "-c", "exec node \"$APP_ENTRY\""]
