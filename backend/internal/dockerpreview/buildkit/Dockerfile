FROM golang:1.26.8-alpine@sha256:8ac98ca534ac3f51e1f420a1dd2c15e74c75cfa0f23f3ad27eb5d7236c349a0c AS build

ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /src
RUN apk add --no-cache patch
ADD --checksum=sha256:75831d4fa991d067f210fe92a57bdd90583b2f801877556ac5263b1a5dae58d9 https://codeload.github.com/moby/buildkit/tar.gz/f55949dea4f03bb9d85b73e9afc9a609291289db /tmp/buildkit.tar.gz
RUN tar -xzf /tmp/buildkit.tar.gz --strip-components=1
COPY proxy-policy-context.patch /tmp/proxy-policy-context.patch
COPY local-add.patch /tmp/local-add.patch
COPY node-proxy-ca.patch /tmp/node-proxy-ca.patch
RUN patch -p1 --fuzz=0 < /tmp/proxy-policy-context.patch \
    && patch -p1 --fuzz=0 < /tmp/local-add.patch \
    && patch -p1 --fuzz=0 < /tmp/node-proxy-ca.patch \
    && gofmt -w util/network/proxyprovider/provider_linux.go
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOPROXY=off go build -mod=vendor -trimpath \
    -tags 'osusergo netgo static_build seccomp grpcnotrace' \
    -ldflags '-X github.com/moby/buildkit/version.Version=v0.35.0-oncrew.1 -X github.com/moby/buildkit/version.Revision=f55949dea4f03bb9d85b73e9afc9a609291289db -X github.com/moby/buildkit/version.Package=github.com/moby/buildkit' \
    -o /out/buildkitd ./cmd/buildkitd

FROM moby/buildkit:v0.35.0@sha256:aa632b921ef07411d2cb77292cd34213d4f7b384001d6fceef1e1f25bf9752bb
COPY --from=build /out/buildkitd /usr/bin/buildkitd
COPY buildkitd.toml /etc/buildkit/buildkitd.toml
