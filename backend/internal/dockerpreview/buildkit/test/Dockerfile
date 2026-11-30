FROM node:22-alpine AS npm-test
WORKDIR /app
RUN npm install --package-lock-only --ignore-scripts --no-audit --no-fund --fetch-retries=0 is-number@7.0.0 \
    && npm ci --ignore-scripts --no-audit --no-fund --fetch-retries=0

FROM alpine:3.21 AS proxy-test

RUN wget -T 15 -q -O /dev/null https://registry.npmjs.org/is-number/latest

RUN if wget -T 15 -O /dev/null https://example.com/ >/tmp/blocked.log 2>&1; then \
      echo "Unexpected access to example.com"; exit 1; \
    fi && grep -F '403 Forbidden' /tmp/blocked.log
