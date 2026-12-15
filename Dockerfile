# syntax=docker/dockerfile:1
#
# Multi-stage build for every image ARTEX ships from this checkout. The default
# target (the last stage) is the complete panel image; the auxiliary images are
# named targets:
#
#   docker build .                        # panel (docker-compose.yml: artex)
#   docker build --target runner .        # sandbox runner, the ONLY component
#                                         #   that mounts /var/run/docker.sock
#   docker build --target worker .        # isolated per-task worker (CONTRACT.md §4)
#   docker build --target egress-proxy .  # per-task egress allowlist proxy (§5)
#   docker build --target devtools .      # development only (docker-compose.dev.yml)
#
# docker-compose.yml selects the target per service with build.target, so
# install.sh / update.sh keep building every image by service name:
#
#   docker compose build artex artex-runner
#   docker compose --profile build-only build artex-worker artex-egress-proxy
#
# BuildKit only builds the requested target and its ancestors, so building the
# worker pays neither the panel's tool downloads nor the frontend build.
# Dockerfile.mcp-rea (optional Node/Java MCP example) and egress-guard/Dockerfile
# (its own minimal build context) stay separate files.
#
# No prebuilt binary in the build context is needed, so a fresh `git clone`
# builds — dist/ is git-ignored and is no longer required.
#
#   frontend (web) -> Go binary with embedded UI (build) -> runtime image
#
# The Go binary is produced by build.sh with the same flags a `./build.sh --release`
# build uses, so the image binary and the release binaries come from one source.

# ------------------------------------------------------------ shared pins ---
# The ffuf release and its SHA-256 digests, declared once: the tools stage
# (panel image) and the worker target both need the same verified binary, and
# before the merge the worker carried a second copy of these pins that a test
# had to keep in sync with the main file. A stage consumes them with a bare
# `ARG FFUF_VERSION` re-declaration.
ARG FFUF_VERSION=v2.3.0
ARG FFUF_SHA256_AMD64=b2a3c725fcb9da175159682f54d6e9149f2905b00d84d155e7efc5d599975ceb
ARG FFUF_SHA256_ARM64=e2d712615d53da797ee929006e41f2df5a7960a5353133db9c150ddaa22ae4e8

# ---------------------------------------------------------------- frontend ---
# Pinned to the Node 22 line the project builds with everywhere (build.sh and the
# frontend stage below). On the build platform
# only; the frontend static export is architecture-independent.
FROM --platform=$BUILDPLATFORM node:22-bookworm-slim@sha256:be979e5523c76fa4d5ca4ebd3099078f220aa47ec39c48ad5b5df9314debd6eb AS web
ENV NEXT_TELEMETRY_DISABLED=1
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
# Cache mounts keep npm, Next.js and Go caches between builds, so an update
# recompiles only what changed. They are not part of the image.
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts
COPY web/ ./
RUN --mount=type=cache,target=/src/web/.next/cache npm run build:static

# --------------------------------------------------------------- Go base ---
# Shared base of every Go build below (panel, runner, worker, egress proxy):
# the exact Go release go.mod requires, the goproxy.cn mirror (proxy.golang.org
# is unreachable from some networks) and the downloaded module set. Deriving
# each build stage from this one keeps the module download to a single layer.
# The official image sets GOTOOLCHAIN=local, so a floating 1.26 tag that lags
# go.mod fails the build; bump this together with the go line in go.mod. The
# binaries are CGO-free, so this stage runs on the build platform and
# cross-compiles to $TARGETARCH without QEMU.
FROM --platform=$BUILDPLATFORM golang:1.26.11-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52 AS gobase
WORKDIR /src
ENV GOPROXY=https://goproxy.cn,direct
COPY go.mod go.sum ./
RUN go mod download

# ------------------------------------------------------------- Go binary ---
FROM gobase AS build
WORKDIR /src
COPY . .
# Reuse the frontend built above; build.sh skips its own frontend step.
COPY --from=web /src/web/out ./internal/interfaces/webui/dist
ARG ARTEX_VERSION=dev
ARG ARTEX_REVISION=
ARG TARGETOS
ARG TARGETARCH
# Same flags as a `./build.sh --release` build (ARTEX_COMPRESS=0, -trimpath,
# -X main.version), driven through build.sh so there is one build path.
RUN --mount=type=cache,target=/root/.cache/go-build \
    ARTEX_SKIP_FRONTEND=1 \
    ARTEX_SKIP_NPM_CI=1 \
    ARTEX_COMPRESS=0 \
    ARTEX_OUTPUT=/out/artex \
    ARTEX_BUILD_VERSION="${ARTEX_VERSION}" \
    ARTEX_REVISION="${ARTEX_REVISION}" \
    bash ./build.sh --target "${TARGETOS:-linux}/${TARGETARCH:-amd64}"

# --------------------------------------------------------------- dev tooling ---
# Used only by docker-compose.dev.yml (build.target: devtools): the Go toolchain
# of the build stage plus the headless debugger the dev overlay runs the backend
# under when ARTEX_DEV_DEBUG=1 (IDE attach on :2345). Never part of a release
# image: the deploy-mode stages above stop at the runtime image.
FROM build AS devtools
RUN go install github.com/go-delve/delve/cmd/dlv@v1.27.2 \
    && dlv version

# -------------------------------------------------------- sandbox runner ---
# ARTEX sandbox runner service (CONTRACT.md §2). The ONLY component that mounts
# /var/run/docker.sock.
FROM gobase AS runner-build
COPY internal/runtime/sandbox/ ./internal/runtime/sandbox/
COPY internal/runtime/managementnet/ ./internal/runtime/managementnet/
COPY cmd/artex-runner/ ./cmd/artex-runner/
ARG ARTEX_VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X main.version=${ARTEX_VERSION}" \
    -o /out/artex-runner ./cmd/artex-runner

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS runner
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=runner-build /out/artex-runner /usr/local/bin/artex-runner
EXPOSE 8789
ENTRYPOINT ["/usr/local/bin/artex-runner"]

# --------------------------------------------------------- egress proxy ---
# ARTEX per-task egress allowlist proxy (HTTP/CONNECT :3128 + SOCKS5 :1080,
# CONTRACT.md §5).
FROM gobase AS egress-build
COPY internal/runtime/sandbox/ ./internal/runtime/sandbox/
COPY internal/runtime/managementnet/ ./internal/runtime/managementnet/
COPY cmd/artex-egress-proxy/ ./cmd/artex-egress-proxy/
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" \
    -o /out/artex-egress-proxy ./cmd/artex-egress-proxy

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS egress-proxy
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 10001 exec && useradd -u 10001 -g 10001 -d /nonexistent -s /usr/sbin/nologin exec
COPY --from=egress-build /out/artex-egress-proxy /usr/local/bin/artex-egress-proxy
USER 10001:10001
EXPOSE 3128 1080
ENTRYPOINT ["/usr/local/bin/artex-egress-proxy"]

# ------------------------------------------------------- per-task worker ---
# ARTEX isolated per-task worker image (CONTRACT.md §4). Runs as uid/gid 10001,
# read-only rootfs, cap_drop ALL, no-new-privileges, mounted ONLY with
# /app/data/tasks/<id>:/workspace:rw and connected ONLY to the per-task
# internal network artex-task-<id>.
FROM gobase AS worker-build
ARG TARGETOS=linux
ARG TARGETARCH
COPY cmd/artex-exec-wrap/ ./cmd/artex-exec-wrap/
COPY cmd/artex-nmap/ ./cmd/artex-nmap/
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/artex-exec-wrap ./cmd/artex-exec-wrap \
 && CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/artex-nmap ./cmd/artex-nmap

# Bundled ffuf binary, fetched and checksum-verified once from the shared pins
# block at the top of this file. The tools stage (panel image) copies the same
# verified binary from here, so the release and its digests are pinned in
# exactly one place.
FROM --platform=$BUILDPLATFORM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS ffuf
ARG TARGETARCH
ARG FFUF_VERSION FFUF_SHA256_AMD64 FFUF_SHA256_ARM64
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates curl; \
    rm -rf /var/lib/apt/lists/*; \
    case "${TARGETARCH:-amd64}" in \
      amd64) FFUF_ARCH=amd64; FFUF_SUM="$FFUF_SHA256_AMD64" ;; \
      arm64) FFUF_ARCH=arm64; FFUF_SUM="$FFUF_SHA256_ARM64" ;; \
      *) echo "unsupported architecture: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    mkdir -p /out /tmp/ffuf/x; \
    asset="ffuf_${FFUF_VERSION#v}_linux_${FFUF_ARCH}.tar.gz"; \
    curl -fsSL --retry 5 --retry-all-errors --retry-delay 2 \
      "https://github.com/ffuf/ffuf/releases/download/${FFUF_VERSION}/${asset}" \
      -o "/tmp/ffuf/${asset}"; \
    got="$(sha256sum "/tmp/ffuf/${asset}" | cut -d' ' -f1)"; \
    if [ "$FFUF_SUM" != "$got" ]; then \
      echo "checksum mismatch for ${asset}: want ${FFUF_SUM} got ${got}" >&2; \
      exit 1; \
    fi; \
    tar -xzf "/tmp/ffuf/${asset}" -C /tmp/ffuf/x; \
    find /tmp/ffuf/x -type f -name ffuf -exec install -m 0755 {} /out/ffuf \; ; \
    [ -x /out/ffuf ] || { echo "ffuf not found in ${asset}" >&2; exit 1; }; \
    rm -rf /tmp/ffuf

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS worker
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
      bash ca-certificates curl dnsutils git iputils-ping jq netcat-openbsd \
      nmap openssh-client perl python3 procps tmux; \
    rm -rf /var/lib/apt/lists/*; \
    groupadd -g 10001 exec; \
    useradd -u 10001 -g 10001 -d /home/exec -m -s /bin/bash exec; \
    mkdir -p /workspace /home/exec /mnt/extra; \
    chown -R 10001:10001 /workspace /home/exec; \
    chown 0:0 /mnt/extra; \
    chmod 0755 /mnt/extra; \
    find / -xdev -perm /6000 -type f -exec chmod a-s {} +

# artex-runner sets PYTHONPYCACHEPREFIX to this directory so Python never reads
# a __pycache__ shipped inside /workspace. Prebuilding the system modules here
# keeps imports from recompiling the stdlib on every run.
RUN python3 -X pycache_prefix=/usr/local/lib/artex-pycache -m compileall -q -j0 \
      "$(python3 -c 'import sysconfig; print(sysconfig.get_path("stdlib"))')" /usr/lib/python3/dist-packages

COPY --from=worker-build /out/artex-exec-wrap /usr/local/bin/artex-exec-wrap
RUN chmod 0755 /usr/local/bin/artex-exec-wrap

# nmap on the worker PATH is the task-proxy TCP connect scan (cmd/artex-nmap):
# /usr/local/bin comes before /usr/bin, and the stock /usr/bin/nmap has no route.
COPY --from=worker-build /out/artex-nmap /usr/local/bin/nmap
RUN chmod 0755 /usr/local/bin/nmap

# Bundled ffuf binary + wordlists: the agent runs in this image, not in the
# panel. The binary is the one the ffuf stage verified above, so the worker and
# the panel carry the same pinned release.
COPY --from=ffuf /out/ffuf /usr/local/bin/ffuf
RUN chmod 0755 /usr/local/bin/ffuf
COPY wordlists/ /opt/wordlists/
RUN chmod -R a+rX /opt/wordlists

# Panel's default skill dir, so ${SKILL_DIR} paths resolve for Bash run here.
COPY skills/ /app/skills/
RUN chmod -R a+rX /app/skills

USER 10001:10001
WORKDIR /workspace
ENV HOME=/home/exec \
    LANG=C.UTF-8 \
    TERM=xterm \
    WORDLISTS_DIR=/opt/wordlists \
    FFUF_WORDLISTS_DIR=/opt/wordlists
CMD ["sleep", "infinity"]

# ------------------------------------------------------- third-party tools ---
# Web-recon toolbox (drost-community take 1, #100): pinned release binaries, staged
# on the build platform and copied into /usr/local/bin of the runtime image so hunt
# workers can run them directly through their Bash tool. Versions pinned per tool;
# upgrade deliberately.
#
# Every archive is verified against a SHA-256 written down here, per asset and per
# architecture, not against the *_checksums.txt of its own GitHub release. Checking
# against that file catches a corrupted or swapped download and a moved tag, but the
# digest and the artifact it describes come from the same publisher and the same
# release: a replacement asset and a replacement checksums file agree with each
# other and the build passes. Pinning the digest here moves that decision out of the
# build, so a swapped asset fails unless the diff that swaps it also changes the
# digest a reviewer reads.
#
# Cost: a version bump is now three edits (the version ARG and the two digests), and
# a publisher re-uploading an asset under the same tag breaks the build until the
# digest is bumped on purpose. That is the trade: the build stops trusting the
# channel it downloads from.
#
# sqlmap has no release binaries: it is a shallow clone of a pinned tag, checked
# against the expected commit, which is the same idea. ffuf has no entry here for
# the same reason the pins are shared: it is fetched once in the ffuf stage above.
FROM --platform=$BUILDPLATFORM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS tools
ARG TARGETARCH
ARG NUCLEI_VERSION=v3.11.1
ARG NUCLEI_SHA256_AMD64=ea63d4ae232808cd7c6bc00d0142428e231fab59dae01042246097d195835ab6
ARG NUCLEI_SHA256_ARM64=8044e3d9768ba0a744b2872c1a87e813006f013da97ca9f50f7661a4203bec07
ARG HTTPX_VERSION=v1.12.0
ARG HTTPX_SHA256_AMD64=9d8439e8b6c9aa7d1e2314817a392e00d5178da3af5652f7475f88868f418f76
ARG HTTPX_SHA256_ARM64=fd7b123c1dfbc3d69f19f524e4eebcd6ec06b9a6cbd56813c76f11645197331e
ARG SUBFINDER_VERSION=v2.17.0
ARG SUBFINDER_SHA256_AMD64=a39c3e5c7a26ef3c430915c4d6cbf7716a00f26769a75e9405aba796142eba37
ARG SUBFINDER_SHA256_ARM64=24913d49dddc1d3a5e99a4a7580da5be980959b9415b96f52c4f7f4124392190
ARG KATANA_VERSION=v1.8.0
ARG KATANA_SHA256_AMD64=cb027ae99d0757061b70c07a15c7a80f62c5a535ab52c4a329f80c4b0a7309d2
ARG KATANA_SHA256_ARM64=80e269210727a855511ffac8dfb01297b2344742acec71a35e8ba4a67a90f0f2
ARG DALFOX_VERSION=v3.2.4
ARG DALFOX_SHA256_AMD64=c11cfd2f8261973f0a2a2a1eba5a147ce77712a29acfa6343f9847fb8bb7eca2
ARG DALFOX_SHA256_ARM64=fd56b0b7da2d06868cd73b504f41d21314629feffcd5bdc97718db1c9dd2fa70
ARG SQLMAP_VERSION=1.9.9
ARG SQLMAP_COMMIT=cceda39208b5aad478de2c3f731df4239d9881f6
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl git unzip \
    && rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in \
      amd64) PD_ARCH=amd64; DALFOX_ARCH=x86_64; \
             NUCLEI_SUM="$NUCLEI_SHA256_AMD64"; HTTPX_SUM="$HTTPX_SHA256_AMD64"; \
             SUBFINDER_SUM="$SUBFINDER_SHA256_AMD64"; KATANA_SUM="$KATANA_SHA256_AMD64"; \
             DALFOX_SUM="$DALFOX_SHA256_AMD64" ;; \
      arm64) PD_ARCH=arm64; DALFOX_ARCH=aarch64; \
             NUCLEI_SUM="$NUCLEI_SHA256_ARM64"; HTTPX_SUM="$HTTPX_SHA256_ARM64"; \
             SUBFINDER_SUM="$SUBFINDER_SHA256_ARM64"; KATANA_SUM="$KATANA_SHA256_ARM64"; \
             DALFOX_SUM="$DALFOX_SHA256_ARM64" ;; \
      *) echo "unsupported architecture: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    mkdir -p /out; \
    fetch() { base="$1"; asset="$2"; want="$3"; name="$4"; \
      rm -rf /tmp/t; mkdir -p /tmp/t/x; \
      curl -fsSL --retry 5 --retry-all-errors --retry-delay 2 "$base/$asset" -o "/tmp/t/$asset"; \
      if [ -z "$want" ]; then echo "no pinned digest for $asset" >&2; exit 1; fi; \
      got="$(sha256sum "/tmp/t/$asset" | cut -d' ' -f1)"; \
      if [ "$want" != "$got" ]; then echo "checksum mismatch for $asset: want $want got $got" >&2; exit 1; fi; \
      case "$asset" in *.zip) unzip -q "/tmp/t/$asset" -d /tmp/t/x ;; *) tar -xzf "/tmp/t/$asset" -C /tmp/t/x ;; esac; \
      find /tmp/t/x -type f -name "$name" -exec install -m 0755 {} /out/ \; ; \
      [ -x "/out/$name" ] || { echo "$name not found in $asset" >&2; exit 1; }; \
      rm -rf /tmp/t; }; \
    gh="https://github.com"; \
    fetch "$gh/projectdiscovery/nuclei/releases/download/$NUCLEI_VERSION" \
      "nuclei_${NUCLEI_VERSION#v}_linux_${PD_ARCH}.zip" "$NUCLEI_SUM" nuclei; \
    fetch "$gh/projectdiscovery/httpx/releases/download/$HTTPX_VERSION" \
      "httpx_${HTTPX_VERSION#v}_linux_${PD_ARCH}.zip" "$HTTPX_SUM" httpx; \
    fetch "$gh/projectdiscovery/subfinder/releases/download/$SUBFINDER_VERSION" \
      "subfinder_${SUBFINDER_VERSION#v}_linux_${PD_ARCH}.zip" "$SUBFINDER_SUM" subfinder; \
    fetch "$gh/projectdiscovery/katana/releases/download/$KATANA_VERSION" \
      "katana_${KATANA_VERSION#v}_linux_${PD_ARCH}.zip" "$KATANA_SUM" katana; \
    fetch "$gh/hahwul/dalfox/releases/download/$DALFOX_VERSION" \
      "dalfox-${DALFOX_VERSION}-linux-${DALFOX_ARCH}-musl.tar.gz" "$DALFOX_SUM" dalfox; \
    git clone --quiet --depth 1 --branch "$SQLMAP_VERSION" https://github.com/sqlmapproject/sqlmap /opt/sqlmap; \
    commit="$(git -C /opt/sqlmap rev-parse HEAD)"; \
    if [ "$commit" != "$SQLMAP_COMMIT" ]; then echo "sqlmap commit mismatch: want $SQLMAP_COMMIT got $commit" >&2; exit 1; fi; \
    rm -rf /opt/sqlmap/.git
# The shared, verified ffuf release (see the ffuf stage), staged with the other
# tools so the runtime image copies all of them in one instruction.
COPY --from=ffuf /out/ffuf /out/ffuf

# -------------------------------------------------------- nuclei templates ---
# nuclei ships no templates in the binary: on first run it clones
# projectdiscovery/nuclei-templates into $HOME/nuclei-templates. Where the process
# cannot reach github.com that install fails softly — it logs "nuclei-templates are
# not installed, installing...", then "no templates found in path", and exits 0, so a
# scan starts with an empty template set and looks like a broken tool. That is the
# normal case behind an egress allowlist, and the case for every agent-run scan: the
# executor's HOME is /app/data/exec-home, not the root-owned home the image is
# built with. Bake the set at a fixed path instead, and point nuclei at it with
# NUCLEI_TEMPLATES_DIR in the runtime stage, so the lookup does not depend on HOME or
# on which user the process runs as. Tag and commit are both pinned and asserted: a
# moved tag fails the build rather than silently changing the template set.
ARG NUCLEI_TEMPLATES_VERSION=v10.5.1
ARG NUCLEI_TEMPLATES_COMMIT=79fb682760ab3d5b0e22afbb44709353cbebf023
RUN set -eux; \
    git clone --quiet --depth 1 --branch "$NUCLEI_TEMPLATES_VERSION" \
      https://github.com/projectdiscovery/nuclei-templates /opt/nuclei-templates; \
    commit="$(git -C /opt/nuclei-templates rev-parse HEAD)"; \
    if [ "$commit" != "$NUCLEI_TEMPLATES_COMMIT" ]; then echo "nuclei-templates commit mismatch: want $NUCLEI_TEMPLATES_COMMIT got $commit" >&2; exit 1; fi; \
    rm -rf /opt/nuclei-templates/.git; \
    count="$(find /opt/nuclei-templates -name '*.yaml' | wc -l)"; \
    echo "baked nuclei templates: $count"; \
    test "$count" -gt 10000

# ---------------------------------------------------------------- runtime ---
FROM python:3.12-slim-bookworm@sha256:44cf1793efa7c7a476bb0f2cff81443f4a072c90c1cb127e2924933daa3e8c64
ARG TARGETARCH
# Common tools: ripgrep / curl / vim, plus a set of recon staples (add/remove as needed).
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates ripgrep curl wget vim git jq unzip xz-utils \
      dnsutils iputils-ping netcat-openbsd inetutils-telnet whois nmap \
      arp-scan arping fping iproute2 netdiscover net-tools nfs-common \
      python3-impacket python3-paramiko python3-scapy rpcbind sqlite3 xxd \
      hashcat hydra john ncrack openssh-client ssh-audit sshpass \
    && rm -rf /var/lib/apt/lists/*
# Python packages needed by agent-generated scripts
RUN pip install --no-cache-dir --break-system-packages \
      requests==2.32.3 \
      beautifulsoup4==4.12.3 \
      lxml==5.3.0 \
      urllib3==2.2.3 \
      pyyaml==6.0.2 \
      jinja2==3.1.4 \
      colorama==0.4.6 \
      tqdm==4.67.1
# Node 22 from the official nodejs.org tarball: bookworm's apt nodejs is 18,
# Playwright requires >=20, and 20 is end-of-life. 22 matches the frontend stage
# of this file. Verified against a digest pinned here rather than against the fetched
# SHASUMS256.txt, for the reason given at the tools stage.
ARG NODE_VERSION=22.23.4
ARG NODE_SHA256_AMD64=1805bcd35e6815559bd2eb97db438d3fdb0eb3a5e6a977b7c1badca76337e9ce
ARG NODE_SHA256_ARM64=6287aa46b6c375d816e63ae66d024fbbfd70404825aabdfdf898a970871d2f4b
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in \
      amd64) NODE_ARCH=x64; want="$NODE_SHA256_AMD64" ;; \
      arm64) NODE_ARCH=arm64; want="$NODE_SHA256_ARM64" ;; \
      *) echo "unsupported architecture: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    base="https://nodejs.org/dist/v${NODE_VERSION}"; \
    asset="node-v${NODE_VERSION}-linux-${NODE_ARCH}.tar.xz"; \
    curl -fsSL --retry 5 --retry-all-errors --retry-delay 2 "$base/$asset" -o "/tmp/$asset"; \
    [ -n "$want" ] || { echo "no pinned digest for $asset" >&2; exit 1; }; \
    got="$(sha256sum "/tmp/$asset" | cut -d' ' -f1)"; \
    if [ "$want" != "$got" ]; then echo "checksum mismatch for $asset: want $want got $got" >&2; exit 1; fi; \
    tar -xJf "/tmp/$asset" -C /usr/local --strip-components=1 --no-same-owner; \
    rm -f "/tmp/$asset"; \
    node --version; npm --version
# Pinned, checksum-verified recon binaries and the sqlmap checkout from the tools stage,
# plus the baked nuclei template set (see the tools stage for why it is baked).
COPY --from=tools /out/ /usr/local/bin/
COPY --from=tools /opt/sqlmap /opt/sqlmap
COPY --from=tools /opt/nuclei-templates /opt/nuclei-templates
# Bundled ffuf wordlists (curated, offline-first): the agent gets a working
# -w path with no download at runtime, which would fail under an egress
# allowlist. Same files as ./wordlists/ in the checkout and release zips.
COPY wordlists/ /opt/wordlists/
# Read by nuclei in preference to $HOME/nuclei-templates, so root and the executor
# resolve the same set. The directory stays root-owned and world-readable; scans
# never need to write to it. The second variable keeps the set frozen: without it a
# start with network access runs the routine template update against the public
# repository, which rewrites the baked tree (and, on a slow link, adds tens of MB to
# the writable layer for a result the bake already provides).
ENV NUCLEI_TEMPLATES_DIR=/opt/nuclei-templates \
    DISABLE_NUCLEI_TEMPLATES_PUBLIC_DOWNLOAD=true \
    WORDLISTS_DIR=/opt/wordlists \
    FFUF_WORDLISTS_DIR=/opt/wordlists
# -duc is what keeps this a check rather than an update: `nuclei -tl` runs the
# automatic nuclei/templates update check first, so it could replace the pinned set
# with the latest release inside the layer we are about to inspect.
RUN set -eux; \
    ln -s /opt/sqlmap/sqlmap.py /usr/local/bin/sqlmap; \
    nuclei -version >/dev/null; httpx -version; subfinder -version; katana -version; \
    ffuf -V >/dev/null; dalfox --version >/dev/null; sqlmap --version >/dev/null; \
    templates="$(nuclei -tl -silent -duc | wc -l)"; \
    echo "nuclei templates visible at build time: $templates"; \
    test "$templates" -gt 10000; \
    echo "bundled wordlists:"; ls -l /opt/wordlists/; \
    test -f /opt/wordlists/common.txt; \
    test -f /opt/wordlists/api.txt; \
    test -f /opt/wordlists/subdomains.txt; \
    test -f /opt/wordlists/params.txt; \
    wc -l /opt/wordlists/*.txt

# bbot recursive recon orchestrator (#117): blacklanternsecurity/bbot, AGPL-3.0
# (same license as ARTEX; standalone CLI dependency, not linked code). Own venv to
# isolate it from the image python, installed from a fully hashed lock
# (requirements-bbot.lock, 60 packages, generated for CPython 3.12). Module
# dependencies are preinstalled (--install-all-deps) so scans never need pip at
# runtime, which would fail under a program's egress allowlist. The lock pins the
# base install; bbot's module extras are still resolved by --install-all-deps.
#
# orjson <= 3.13.0 is unpatched (CVE-2026-111182, CVE-2026-111186,
# CVE-2026-111189). Trail of Bits' meteorjson fork keeps the 3.13 API and fixes
# the reported flaws; meteorjson-orjson installs a .pth import hook so bbot's
# `import orjson` resolves to meteorjson. orjson itself is removed after bbot's
# own dependency install; the assertion below fails the build if the hook is not
# in effect.
ARG BBOT_VERSION=3.1.0
COPY requirements-bbot.lock /tmp/requirements-bbot.lock
COPY requirements-bbot-meteorjson.lock /tmp/requirements-bbot-meteorjson.lock
# arm64: bbot's Chrome and retirejs's Node are x86-64; use native builds.
RUN set -eux; \
    python -m venv /opt/bbot; \
    /opt/bbot/bin/pip install --no-cache-dir --require-hashes -r /tmp/requirements-bbot.lock; \
    /opt/bbot/bin/pip install --no-cache-dir --require-hashes -r /tmp/requirements-bbot-meteorjson.lock; \
    rm -f /tmp/requirements-bbot.lock /tmp/requirements-bbot-meteorjson.lock; \
    /opt/bbot/bin/python -c 'import bbot, sys; assert bbot.__version__ == sys.argv[1], bbot.__version__' "$BBOT_VERSION"; \
    ln -s /opt/bbot/bin/bbot /usr/local/bin/bbot; \
    # raw.githubusercontent.com is unreachable from some networks; the setup-time
    # download hard-fails the dry-run below. Serve the same file from the jsDelivr
    # CDN (mirrored from the same GitHub repo, gcore edge is reachable in China).
    sed -i 's#https://raw.githubusercontent.com/RetireJS/retire.js/master/repository/jsrepository-v4.json#https://gcore.jsdelivr.net/gh/RetireJS/retire.js@master/repository/jsrepository-v4.json#' "$(/opt/bbot/bin/python -c 'import bbot, os; print(os.path.dirname(bbot.__file__))')/modules/retirejs.py"; \
    if [ "${TARGETARCH:-amd64}" = "arm64" ]; then \
      apt-get update; \
      apt-get install -y --no-install-recommends chromium; \
      rm -rf /var/lib/apt/lists/*; \
      bbot_dir="$(/opt/bbot/bin/python -c 'import bbot, os; print(os.path.dirname(bbot.__file__))')"; \
      sed -i 's/linux-x64/linux-arm64/g' "$bbot_dir/modules/retirejs.py"; \
    fi; \
    # System libraries of bbot's downloaded Chrome (amd64): the build-time dry-run
    # below hard-fails gowitness without them (first symptom: libxkbcommon.so.0).
    # Harmless on arm64, where apt chromium brings its own set.
    apt-get update; \
    apt-get install -y --no-install-recommends \
      libx11-6 libxcb1 libxext6 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 \
      libxkbcommon0 libgbm1 libglib2.0-0 libpango-1.0-0 libcairo2 \
      libnss3 libnspr4 libatk1.0-0 libatk-bridge2.0-0 libcups2 libdrm2 \
      libasound2 libatspi2.0-0; \
    rm -rf /var/lib/apt/lists/*; \
    bbot -y --install-all-deps; \
    if [ "${TARGETARCH:-amd64}" = "arm64" ]; then \
      printf '\nmodules:\n  gowitness:\n    chrome_path: /usr/bin/chromium\n' >> /root/.config/bbot/bbot.yml; \
    fi; \
    bbot --version >/dev/null; \
    /opt/bbot/bin/pip uninstall -y orjson; \
    /opt/bbot/bin/python -c 'import orjson, meteorjson; assert orjson is meteorjson, orjson.__file__'; \
    ok=0; \
    for i in 1 2 3; do \
      bbot --dry-run -t example.com -m wafw00f,paramminer_getparams,lightfuzz,sslcert,gowitness,retirejs --no-color >/tmp/bbot-dry.log 2>&1 || true; \
      if ! grep -qE "Installing|ERRR|CRITICAL" /tmp/bbot-dry.log; then ok=1; break; fi; \
      echo "bbot dry-run attempt $i hit Installing/ERRR/CRITICAL; retrying"; \
    done; \
    [ "$ok" = "1" ] || { cat /tmp/bbot-dry.log; exit 1; }


# Preinstall Playwright MCP and CLI (globally) so no network download is needed at runtime.
# @playwright/mcp: the seeded browser MCP runs the playwright-mcp binary directly.
# `npx @playwright/mcp` is not used: it queries the npm registry on every start even
# with the package installed globally.
# @playwright/cli: provides playwright-cli, verified with --help right after install.
# Then install playwright (browser management) and preinstall chromium plus its system
# dependencies via --with-deps. @playwright/mcp and @playwright/cli bundle their own
# playwright-core, which can expect a different Chromium build than
# playwright@PLAYWRIGHT_VERSION installs, so that build is installed as well (second
# install line); without it neither can launch a browser. All three packages are
# pinned; upgrade deliberately. Each pin must bundle Chromium 157.0.8103.50 or later
# (the pins below all bundle 159.0.8154.6, Playwright revision 1255), and
# server/playwright_pins_test.go refuses older ones.
ARG PLAYWRIGHT_MCP_VERSION=0.0.86
ARG PLAYWRIGHT_CLI_VERSION=0.1.25
ARG PLAYWRIGHT_VERSION=1.65.1
# playwright-core's exports map hides cli.js from require.resolve, so run the
# binary npm links for @playwright/mcp instead: it is the copy MCP actually
# loads, and it installs the Chromium revision that copy expects.
RUN npm install -g "@playwright/mcp@${PLAYWRIGHT_MCP_VERSION}" "@playwright/cli@${PLAYWRIGHT_CLI_VERSION}" "playwright@${PLAYWRIGHT_VERSION}" \
    && playwright-cli --help \
    && playwright install --with-deps chromium \
    && "$(npm root -g)/@playwright/mcp/node_modules/.bin/playwright-core" install chromium \
    && rm -rf /var/lib/apt/lists/*
# Agent processes run as the executor with HOME and XDG_CACHE_HOME in the data
# directory (server/execpriv_unix.go); the browsers installed above stay in root's
# cache, which /root's 0711 lets the executor reach.
ENV PLAYWRIGHT_BROWSERS_PATH=/root/.cache/ms-playwright
WORKDIR /app
# A passwd and group entry for the agent executor (the default -exec-uid and
# -exec-gid, 10001). Agent processes and stdio MCP servers run as that uid, and
# programs that look their own user up refuse to start without an entry: ssh
# exits with "No user exists for uid 10001". The home is the executor home the
# server prepares under the data directory. A custom -exec-uid needs its own entry.
RUN groupadd --gid 10001 artex-exec \
    && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /app/data/exec-home \
       --shell /usr/sbin/nologin artex-exec
# Binary compiled from source in the build stage above.
COPY --from=build /out/artex /app/artex
# Daemon startup script: relaunches the process after a crash and forwards SIGTERM
# to artex — docker stop only signals PID 1; without forwarding, artex never receives it,
# cannot shut down gracefully, and is hard-killed by SIGKILL after 10 seconds.
COPY start.sh /app/start.sh
RUN chmod 0711 /app \
    && chmod +x /app/artex /app/start.sh \
    && mkdir -p -m 0700 /app/keys \
    && chmod 0711 /root
# No setuid or setgid programs (su, passwd, mount, bbot's chrome_sandbox, ...): an
# agent process runs as the executor and must not regain root through one, even
# when the container runs without docker-compose.yml's no-new-privileges.
RUN find / -xdev -perm /6000 -type f -exec chmod a-s {} +
COPY skills/ /app/skills/
# Declared last: an ARG is part of the cache key of every RUN after it, and the
# revision changes on each commit, so declaring it earlier rebuilt the whole stage.
ARG ARTEX_VERSION=dev
ARG ARTEX_REVISION=
LABEL org.opencontainers.image.title="ARTEX" \
      org.opencontainers.image.version="${ARTEX_VERSION}" \
      org.opencontainers.image.revision="${ARTEX_REVISION}"
# persistence points: data/ (traffic index, task files, transcripts) and keys/ (jwt.key, secret.key, via ARTEX_JWT_KEY_DIR)
VOLUME ["/app/data", "/app/keys"]
EXPOSE 8787 8788
ENTRYPOINT ["/app/start.sh"]
CMD ["-addr", ":8787", "-proxy", ":8788"]
