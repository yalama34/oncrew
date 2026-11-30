FROM alpine:3.21

RUN wget -T 15 -q -O /dev/null https://registry.npmjs.org/is-number/latest

RUN if wget -T 15 -O /dev/null https://example.com/ >/tmp/blocked.log 2>&1; then \
      echo "Unexpected access to example.com"; exit 1; \
    fi && grep -F '403 Forbidden' /tmp/blocked.log
