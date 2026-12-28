#!/usr/bin/env bash
# İmaj duman testi (CI imajlar.yml duman / duman-postgres / imaj-arm64). Ortam: IMAJ, TUR (latest|postgres),
# isteğe bağlı BEKLE (/healthz için saniye, varsayılan 120; QEMU arm64 yavaş) ve MIMARI (uname -m beklenen, ör. aarch64).
set -euo pipefail
docker volume create duman-data
docker run -d --name duman -p 127.0.0.1:8080:8080 -v duman-data:/data "$IMAJ"

# /healthz 200 dönene kadar bekle (varsayılan en fazla 120 sn).
for _ in $(seq 1 "${BEKLE:-120}"); do
  kod=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/healthz || true)
  [ "$kod" = 200 ] && break
  sleep 1
done
[ "$kod" = 200 ] || { echo "::error::/healthz 200 dönmedi ($kod)"; exit 1; }

# Mimari: arm64 imajı gerçekten arm64 olarak çalışıyor mu (QEMU).
if [ -n "${MIMARI:-}" ]; then
  m=$(docker exec duman uname -m)
  echo "mimari: $m"
  [ "$m" = "$MIMARI" ] || { echo "::error::beklenen mimari $MIMARI, gelen $m"; exit 1; }
  docker exec duman sh -c 'od -An -tx1 -j18 -N2 "$(command -v uptime)"'
fi

# Sürüm: commit'in kısa özeti gömülü olmalı.
surum=$(docker exec duman uptime version)
echo "sürüm: $surum"
[ "$surum" = "${GITHUB_SHA::7}" ] || { echo "::error::beklenen sürüm ${GITHUB_SHA::7}, gelen $surum"; exit 1; }

# İlk yönetici + komut satırından şifre sıfırlama (ek bayrak olmadan).
giris() {
  curl -s -o /dev/null -w '%{http_code}' -X POST -H 'X-Uptime: 1' -H 'Content-Type: application/json' \
    -d "{\"username\":\"duman\",\"password\":\"$1\"}" "http://127.0.0.1:8080/api/auth/$2"
}
[ "$(giris eski-sifre-123 setup)" = 200 ] || { echo "::error::ilk kurulum başarısız"; exit 1; }
printf 'yeni-sifre-456\n' | docker exec -i duman uptime sifre-sifirla duman
[ "$(giris eski-sifre-123 login)" = 401 ] || { echo "::error::eski şifre hâlâ geçiyor"; exit 1; }
[ "$(giris yeni-sifre-456 login)" = 200 ] || { echo "::error::yeni şifreyle giriş olmadı"; exit 1; }

if [ "$TUR" = postgres ]; then
  # Aynı /data'da ikinci container PostgreSQL'i açmamalı: kilidi
  # bekleyip süre dolunca hata ile çıkmalı; ilki çalışmaya devam etmeli.
  docker run -d --name duman-2 -e UPTIME_LOCK_WAIT=5 -v duman-data:/data "$IMAJ"
  cikis=$(timeout 60 docker wait duman-2)
  docker logs duman-2
  [ "$cikis" = 1 ] || { echo "::error::ikinci container beklenmedik çıkış kodu: $cikis"; exit 1; }
  [ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/healthz)" = 200 ] || { echo "::error::ilk container etkilendi"; exit 1; }
fi

# Düzgün kapanış.
docker stop duman
[ "$(docker inspect duman --format '{{.State.ExitCode}}')" = 0 ] || { echo "::error::kapanış çıkış kodu sıfır değil"; exit 1; }
