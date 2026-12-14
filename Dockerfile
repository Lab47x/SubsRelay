# AgenticID container: the agid binary plus what Claude Code and Codex need.
# Claude Code and Codex themselves are installed by `agid setup` into the
# /data volume, so they keep their sign-ins and updates across image upgrades.
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
# The release workflow passes the machine service's public key, so the published image holds Runs
# to a Plan. An image built without it enforces nothing, like any build from source.
ARG ACCOUNT_KEYS=
ARG ACCOUNT_SERVICE=https://machines.subsrelay.com
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION} \
      -X github.com/lab47x/agenticid/internal/account.publicKeys=${ACCOUNT_KEYS} \
      -X github.com/lab47x/agenticid/internal/account.serviceURL=${ACCOUNT_SERVICE}" \
    -o /out/agid ./cmd/agid

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl git ripgrep bash procps \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --home-dir /data --uid 1000 agid \
 && mkdir -p /workspaces && chown agid:agid /workspaces
COPY --from=build /out/agid /usr/local/bin/agid
ENV HOME=/data \
    AGID_HOME=/data/.agenticid \
    AGID_HEADLESS=1 \
    AGID_WORKSPACE=/workspaces \
    PATH=/data/.local/bin:/data/.codex/bin:/data/.npm-global/bin:$PATH
USER agid
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=5s CMD curl -fsS http://127.0.0.1:8787/healthz || exit 1
ENTRYPOINT ["agid"]
# Inside the container the server must listen on all interfaces; publish the
# port on the host's 127.0.0.1 only (see docker-compose.yml).
CMD ["serve", "--listen", "0.0.0.0:8787", "--allow-insecure-remote", "--wait-for-setup"]
