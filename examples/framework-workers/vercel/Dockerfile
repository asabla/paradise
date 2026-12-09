FROM node:26.15.0-bookworm-slim@sha256:4a5807762790d6e489c993634938788d597859e636be4c5219f4f3690119ba2f
ARG FRAMEWORK=vercel
WORKDIR /app
ENV HOME=/tmp OTEL_SDK_DISABLED=true
COPY --chmod=0444 ${FRAMEWORK}/package*.json ./
RUN npm ci --ignore-scripts --omit=dev --no-audit --no-fund
COPY --chmod=0444 ${FRAMEWORK}/application.ts model-gateway.ts node-host.ts ./
COPY --chmod=0555 paradise-runtime /app/runtime
USER 10001:10001
ENTRYPOINT ["node","/app/node-host.ts"]
