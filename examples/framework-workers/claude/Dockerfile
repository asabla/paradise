FROM node:26.15.0-bookworm-slim@sha256:4a5807762790d6e489c993634938788d597859e636be4c5219f4f3690119ba2f
WORKDIR /app
COPY --chmod=0444 package*.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY --chmod=0444 application.mjs worker.mjs ./
USER 10001:10001
ENTRYPOINT ["node","/app/worker.mjs"]
