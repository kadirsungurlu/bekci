#!/bin/sh
# Yayın öncesi zafiyet bekçisi: imajda düzeltmesi yayımlanmış YÜKSEK/KRİTİK
# açık varsa 1 ile çıkar (CI kırmızı). Kullanım: sh scripts/imaj-tara.sh <yerel imaj>
# İstisnalar .trivyignore.yaml'da; her kayıt gerekçe (statement) ve bitiş
# tarihi (expired_at) ister, yoksa tarama hiç başlamaz.
# Trivy, sürümü ve özeti sabit imajdan çalışır (eylem/etiket kaydırmasına kapalı).
set -eu
IMAJ=${1:?kullanım: imaj-tara.sh <imaj>}
ISTISNA=${ISTISNA:-.trivyignore.yaml}
TRIVY=${TRIVY_IMAJ:-aquasec/trivy:0.76.2@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb}

if [ -f "$ISTISNA" ]; then
  python3 - "$ISTISNA" <<'PY'
import re, sys, datetime
yol = sys.argv[1]
kayit, hatalar = None, []
def bitir(k):
    if k is None: return
    if not k.get("statement"): hatalar.append(f"{k['id']}: gerekçe (statement) yok")
    t = k.get("expired_at", "")
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}", t): hatalar.append(f"{k['id']}: bitiş tarihi (expired_at YYYY-AA-GG) yok")
    elif datetime.date.fromisoformat(t) < datetime.date.today(): hatalar.append(f"{k['id']}: istisnanın süresi {t} tarihinde doldu")
for satir in open(yol, encoding="utf-8"):
    m = re.match(r"\s*-\s*id:\s*(\S+)", satir)
    if m:
        bitir(kayit); kayit = {"id": m.group(1)}; continue
    m = re.match(r"\s+(statement|expired_at):\s*(.*?)\s*$", satir)
    if m and kayit is not None:
        kayit[m.group(1)] = m.group(2).strip("\"'")
bitir(kayit)
if hatalar:
    for h in hatalar: print(f"::error::{yol}: {h}")
    sys.exit(2)
PY
  ek="--ignorefile /w/$ISTISNA"
else
  ek=""
fi

mkdir -p "${TRIVY_CACHE:-$HOME/.cache/trivy}"
# shellcheck disable=SC2086
docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "${TRIVY_CACHE:-$HOME/.cache/trivy}:/root/.cache/trivy" \
  -v "$PWD:/w:ro" -w /w \
  "$TRIVY" image --image-src docker --scanners vuln --pkg-types os,library \
  --ignore-unfixed --severity HIGH,CRITICAL --exit-code 1 --no-progress --skip-version-check $ek "$IMAJ"
