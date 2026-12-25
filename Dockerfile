# Uptime — Coolify: Build Pack = Dockerfile, Port 8080, kalıcı depolama /data
#
# Temel imajlar digest ile sabitlenmiştir (tekrarlanabilir derleme). Güncellemek
# için: docker buildx imagetools inspect <imaj:etiket> → "Digest" satırı.

# 1) Arayüz
# node:24-alpine
FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# 2) Uygulama (arayüz ikilinin içine gömülür)
# golang:1.27.5-alpine
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
ARG SOURCE_COMMIT=dev
# Sürüm etiketinden derlemede (v1.2.3) sürüm numarası, aksi hâlde commit kısa özeti.
ARG VERSION=
# Derleme her zaman derleyen makinenin mimarisinde çalışır (--platform=$BUILDPLATFORM);
# hedef mimari (amd64/arm64) Go'nun çapraz derlemesiyle üretilir, emülasyon gerekmez.
ARG TARGETOS=linux
ARG TARGETARCH
# Ajan güncellemelerinin doğrulandığı açık anahtar; boş: projenin anahtarı
# (internal/agentupdate). Kendi anahtarınızla imzalayan çatallar için.
ARG AGENT_SIGNING_PUBKEY=
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH:-$(go env GOARCH)} go build -trimpath \
      -ldflags "-s -w -X github.com/kadirsungurlu/bekci/lisans.DerlemeZamani=$(date -u +%Y-%m-%dT%H:%M:%SZ) -X github.com/kadirsungurlu/bekci/uygulama.version=${VERSION:-$(echo ${SOURCE_COMMIT} | cut -c1-7)}${AGENT_SIGNING_PUBKEY:+ -X github.com/kadirsungurlu/bekci/internal/agentupdate.PublicKeyBase64=$AGENT_SIGNING_PUBKEY}" \
      -o /out/uptime ./cmd/uptime
# Başka platformların ajan programları (aynı sürüm): sunucular panelden
# indirir (GET /api/probe/binary?os=…&arch=…). İmajın kendi platformu atlanır
# (çalışan program sunulur). Her biri imaja ~38 MB ekler; yalnızca Windows
# için: --build-arg AGENT_PLATFORMS="windows/amd64"
ARG AGENT_PLATFORMS="windows/amd64 linux/amd64 linux/arm64"
RUN --mount=type=cache,target=/root/.cache/go-build mkdir -p /out/agents && self=${TARGETOS}/${TARGETARCH:-$(go env GOARCH)} && \
    for p in ${AGENT_PLATFORMS}; do \
      [ "$p" = "$self" ] && continue; \
      os=${p%/*}; arch=${p#*/}; ext=; [ "$os" = windows ] && ext=.exe; \
      CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
        -ldflags "-s -w -X github.com/kadirsungurlu/bekci/lisans.DerlemeZamani=$(date -u +%Y-%m-%dT%H:%M:%SZ) -X github.com/kadirsungurlu/bekci/uygulama.version=${VERSION:-$(echo ${SOURCE_COMMIT} | cut -c1-7)}${AGENT_SIGNING_PUBKEY:+ -X github.com/kadirsungurlu/bekci/internal/agentupdate.PublicKeyBase64=$AGENT_SIGNING_PUBKEY}" \
        -o /out/agents/uptime-$os-$arch$ext ./cmd/uptime || exit 1; \
    done
# Ajan programlarının imzası (otomatik güncelleme; internal/agentupdate):
# yalnızca sürüm numaralı derlemede ve imza anahtarı BuildKit sırrı olarak
# verildiyse (CI: AGENT_SIGNING_KEY). Anahtar katmana girmez; çıktı yalnızca
# .sig dosyalarıdır. Sır yoksa derleme imzasızdır: panel ajanlara güncelleme
# sunmaz. Yerel: docker build --secret id=agent_signing_key,src=anahtar.pem
RUN --mount=type=cache,target=/root/.cache/go-build --mount=type=secret,id=agent_signing_key \
    if [ -n "${VERSION}" ] && [ -s /run/secrets/agent_signing_key ]; then \
      self=${TARGETOS}/${TARGETARCH:-$(go env GOARCH)}; set -- "$self=/out/uptime"; \
      for f in /out/agents/uptime-*; do \
        b=${f##*/uptime-}; b=${b%.exe}; set -- "$@" "${b%-*}/${b##*-}=$f"; \
      done; \
      lf=; [ -n "${AGENT_SIGNING_PUBKEY}" ] && lf="-X github.com/kadirsungurlu/bekci/internal/agentupdate.PublicKeyBase64=${AGENT_SIGNING_PUBKEY}"; \
      go run ./cmd/ajanimza imzala -anahtar /run/secrets/agent_signing_key -surum "${VERSION}" -cikti /out/agents "$@" && \
      go run -ldflags "$lf" ./cmd/ajanimza dogrula -surum "${VERSION}" -cikti /out/agents "$@" || exit 1; \
    else echo "ajan imzası yok (imzasız derleme): panel ajanlara güncelleme sunmaz"; fi

# 3) Çalışma imajı
# alpine:3.25
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# postgresql18-client: gece yedeği (pg_dump) dış veritabanında da çalışsın.
# Ana sürüm compose'daki veritabanıyla aynı (18).
# APK_TAZE (CI: günün tarihi) değişince bu katman yeniden kurulur; yoksa
# önbellekten gelen eski katman Alpine güvenlik yamalarını almaz.
ARG APK_TAZE=yerel
RUN echo "apk tazeleme: ${APK_TAZE}" \
    && apk upgrade --no-cache \
    && apk add --no-cache ca-certificates postgresql18-client su-exec \
    && adduser -D -H -u 1000 uptime \
    && mkdir -p /data \
    && chown uptime:uptime /data
COPY --from=build /out/uptime /usr/local/bin/uptime
COPY --from=build /out/agents/ /usr/local/share/uptime/agents/
COPY --chmod=0755 deploy/giris.sh /usr/local/bin/giris.sh

# Ping yetkisiz (UDP tabanlı ICMP) çalışır; Docker'ın varsayılan
# net.ipv4.ping_group_range ayarı buna izin verir, root gerekmez.
# USER yok: giriş betiği (deploy/giris.sh) root başlarsa yalnız cihaz kimliği
# dosyalarını (Pro cihaza bağlı lisans) /run/bekci/cihaz altına kopyalar ve
# su-exec ile uptime kullanıcısına düşer; program hiçbir zaman root çalışmaz.
ENV ADDR=:8080 \
    BEKCI_CIHAZ_DIZIN=/run/bekci/cihaz \
    DATA_DIR=/data \
    TZ=Europe/Istanbul
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --start-interval=2s --retries=3 \
    CMD [ "$ADDR" = "-" ] || [ -e /tmp/uptime-bekliyor ] || wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/giris.sh"]
