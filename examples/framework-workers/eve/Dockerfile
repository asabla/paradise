FROM node:26.15.0-bookworm-slim@sha256:4a5807762790d6e489c993634938788d597859e636be4c5219f4f3690119ba2f
WORKDIR /app
COPY --chmod=0444 package*.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY agent ./agent
COPY --chmod=0444 start.mjs .
RUN --network=none chmod -R a+rX,go-w agent && OTEL_SDK_DISABLED=true EVE_TRACES_CONTENT=off ./node_modules/.bin/eve build
USER 10001:10001
RUN --network=none node --input-type=module -e 'import { access } from "node:fs/promises"; await access("start.mjs", 4); await import("./agent/lib/model.mjs")'
ENTRYPOINT ["node","start.mjs"]
