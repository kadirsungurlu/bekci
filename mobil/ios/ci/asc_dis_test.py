#!/usr/bin/env python3
"""TestFlight dış test hazırlığı (App Store Connect API).

Yaptıkları (yalnız --uygula ile; bayraksız kuru kip, yalnız ne yapacağını yazar):
  1. "Dış Test" beta grubu yoksa oluşturur (dış grup, herkese açık bağlantı kapalı, geri bildirim açık).
  2. Beta uygulama yerelleştirmeleri (tr, en-US): açıklama, geri bildirim e-postası, pazarlama ve
     gizlilik adresi. Metinler metadata/<dil>/ dosyalarından.
  3. Beta inceleme bilgisi: demo hesabı gerekmez, inceleme notu metadata/en-US/review_notes.txt;
     iletişim adı/e-posta/telefonu ASC'deki mevcut değerlerden ya da ASC_ILETISIM_* ortamından;
     yoksa adım atlanır ve raporlanır (uydurulmaz; ASC iletişim alanları olmadan kaydetmez).

Ayrı ve varsayılan kapalı: --incelemeye-gonder: en son derlemeyi gruba ekler ve dış beta
incelemesine gönderir (betaAppReviewSubmissions). Bu bayrak --uygula olmadan çalışmaz.

Anahtar: ortamda ASC_KEY_ID, ASC_ISSUER_ID, ASC_KEY_PATH yoksa /root/.secrets/apple/asc.env
(ya da ASC_ENV ile verilen dosya). Bağımlılık: PyJWT + cryptography (bu sunucuda /root/.venv-apple).
  /root/.venv-apple/bin/python mobil/ios/ci/asc_dis_test.py [--uygula] [--incelemeye-gonder]
"""
import argparse
import json
import os
import pathlib
import sys
import time
import urllib.error
import urllib.request

import jwt

APP_ID = os.environ.get("ASC_APP_ID", "6842429035")
GRUP_ADI = "Dış Test"
KOK = pathlib.Path(__file__).resolve().parent
META = KOK / "metadata"
DILLER = ["tr", "en-US"]
API = "https://api.appstoreconnect.apple.com"


def ortam():
    env = {k: os.environ[k] for k in ("ASC_KEY_ID", "ASC_ISSUER_ID", "ASC_KEY_PATH") if k in os.environ}
    if len(env) < 3:
        yol = os.environ.get("ASC_ENV", "/root/.secrets/apple/asc.env")
        for satir in open(yol):
            if "=" in satir and not satir.lstrip().startswith("#"):
                k, v = satir.strip().split("=", 1)
                env.setdefault(k, v.strip().strip('"').strip("'"))
    return env


ENV = ortam()
TOK = jwt.encode(
    {"iss": ENV["ASC_ISSUER_ID"], "iat": int(time.time()), "exp": int(time.time()) + 900, "aud": "appstoreconnect-v1"},
    open(ENV["ASC_KEY_PATH"]).read(), algorithm="ES256", headers={"kid": ENV["ASC_KEY_ID"]},
)


def istek(yontem, yol, govde=None):
    veri = json.dumps(govde).encode() if govde is not None else None
    r = urllib.request.Request(API + yol, data=veri, method=yontem,
                               headers={"Authorization": "Bearer " + TOK, "Content-Type": "application/json"})
    try:
        b = urllib.request.urlopen(r, timeout=60).read()
    except urllib.error.HTTPError as e:
        ayr = e.read().decode(errors="replace")
        try:
            ayr = "; ".join(x.get("detail") or x.get("title", "") for x in json.loads(ayr).get("errors", []))
        except ValueError:
            pass
        raise SystemExit(f"ASC {yontem} {yol}: HTTP {e.code}: {ayr}")
    return json.loads(b) if b else {}


def oku(dil, ad):
    p = META / dil / f"{ad}.txt"
    return p.read_text(encoding="utf-8").strip() if p.exists() else ""


def ozet(d):
    return json.dumps(d, ensure_ascii=False)[:300]


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--uygula", action="store_true", help="değişiklikleri gerçekten yap (yoksa kuru kip)")
    ap.add_argument("--incelemeye-gonder", action="store_true",
                    help="en son derlemeyi gruba ekle ve dış beta incelemesine gönder (varsayılan kapalı)")
    a = ap.parse_args()
    if a.incelemeye_gonder and not a.uygula:
        raise SystemExit("--incelemeye-gonder yalnız --uygula ile birlikte çalışır")
    kip = "UYGULA" if a.uygula else "KURU KİP (değişiklik yok)"
    print(f"uygulama {APP_ID}, {kip}")

    # 1. Beta grubu
    gruplar = istek("GET", f"/v1/apps/{APP_ID}/betaGroups?limit=200")["data"]
    for g in gruplar:
        at = g["attributes"]
        print(f"  grup: {at['name']} ({g['id']}) {'iç' if at.get('isInternalGroup') else 'dış'}")
    grup = next((g for g in gruplar if g["attributes"]["name"] == GRUP_ADI), None)
    if grup:
        print(f"[var] '{GRUP_ADI}' grubu: {grup['id']}")
    else:
        govde = {"data": {"type": "betaGroups",
                          "attributes": {"name": GRUP_ADI, "isInternalGroup": False,
                                         "publicLinkEnabled": False, "feedbackEnabled": True},
                          "relationships": {"app": {"data": {"type": "apps", "id": APP_ID}}}}}
        if a.uygula:
            grup = istek("POST", "/v1/betaGroups", govde)["data"]
            print(f"[oluşturuldu] '{GRUP_ADI}' grubu: {grup['id']}")
        else:
            print(f"[oluşturulacak] '{GRUP_ADI}' grubu: {ozet(govde['data']['attributes'])}")

    # Mevcut iletişim bilgisi (uydurma yok): beta inceleme ayrıntısı + mevcut beta yerelleştirmeleri.
    detay = istek("GET", f"/v1/apps/{APP_ID}/betaAppReviewDetail")["data"]
    dat = detay["attributes"]
    yerel = istek("GET", f"/v1/apps/{APP_ID}/betaAppLocalizations?limit=50")["data"]
    eposta = dat.get("contactEmail") or next(
        (y["attributes"].get("feedbackEmail") for y in yerel if y["attributes"].get("feedbackEmail")), None) or ""

    # 2. Beta uygulama yerelleştirmeleri
    for dil in DILLER:
        hedef = {"description": oku(dil, "description")[:4000],
                 "marketingUrl": oku(dil, "marketing_url"),
                 "privacyPolicyUrl": oku(dil, "privacy_url")}
        if eposta:
            hedef["feedbackEmail"] = eposta
        var = next((y for y in yerel if y["attributes"]["locale"] == dil), None)
        if var:
            fark = {k: v for k, v in hedef.items() if var["attributes"].get(k) != v}
            if not fark:
                print(f"[aynı] beta yerelleştirme {dil}")
                continue
            if a.uygula:
                istek("PATCH", f"/v1/betaAppLocalizations/{var['id']}",
                      {"data": {"type": "betaAppLocalizations", "id": var["id"], "attributes": fark}})
                print(f"[güncellendi] beta yerelleştirme {dil}: {', '.join(fark)}")
            else:
                print(f"[güncellenecek] beta yerelleştirme {dil}: {', '.join(fark)}")
        else:
            govde = {"data": {"type": "betaAppLocalizations", "attributes": {"locale": dil, **hedef},
                              "relationships": {"app": {"data": {"type": "apps", "id": APP_ID}}}}}
            if a.uygula:
                y = istek("POST", "/v1/betaAppLocalizations", govde)["data"]
                print(f"[oluşturuldu] beta yerelleştirme {dil}: {y['id']}")
            else:
                print(f"[oluşturulacak] beta yerelleştirme {dil}: {', '.join(hedef)}")

    # 3. Beta inceleme ayrıntısı: demo hesabı gerekmez, not dosyadan; iletişim alanlarına dokunulmaz.
    # ASC bu kaydı dört iletişim alanı dolu olmadan kaydetmez (HTTP 409). Değer yalnız ASC'deki
    # mevcut kayıttan ya da ortamdan (ASC_ILETISIM_AD/SOYAD/EPOSTA/TELEFON) gelir; uydurulmaz.
    iletisim = {"contactFirstName": "ASC_ILETISIM_AD", "contactLastName": "ASC_ILETISIM_SOYAD",
                "contactEmail": "ASC_ILETISIM_EPOSTA", "contactPhone": "ASC_ILETISIM_TELEFON"}
    notlar = oku("en-US", "review_notes")[:4000]
    hedef = {"demoAccountRequired": False, "notes": notlar}
    for alan, ort in iletisim.items():
        if not dat.get(alan) and os.environ.get(ort):
            hedef[alan] = os.environ[ort]
    fark = {k: v for k, v in hedef.items() if dat.get(k) != v}
    eksik = [k for k in iletisim if not (dat.get(k) or hedef.get(k))]
    if fark and eksik:
        print(f"[atlandı] beta inceleme ayrıntısı ({', '.join(fark)}): ASC iletişim alanları olmadan kaydetmiyor")
    elif fark:
        if a.uygula:
            istek("PATCH", f"/v1/betaAppReviewDetails/{detay['id']}",
                  {"data": {"type": "betaAppReviewDetails", "id": detay["id"], "attributes": fark}})
            print(f"[güncellendi] beta inceleme ayrıntısı: {', '.join(fark)}")
        else:
            print(f"[güncellenecek] beta inceleme ayrıntısı: {', '.join(fark)}")
    else:
        print("[aynı] beta inceleme ayrıntısı")
    if eksik:
        print(f"[BOŞ] beta inceleme iletişim alanları: {', '.join(eksik)} "
              f"(ASC'de elle ya da {', '.join(iletisim[k] for k in eksik)} ile doldurulmalı)")
    if not eposta:
        print("[BOŞ] geri bildirim e-postası: ASC'de kayıtlı değer yok, alan boş bırakıldı")

    # 4. İsteğe bağlı: en son derlemeyi dış incelemeye gönder.
    if a.incelemeye_gonder:
        if not grup:
            raise SystemExit("grup yok")
        b = istek("GET", f"/v1/builds?filter[app]={APP_ID}&sort=-uploadedDate&limit=1")["data"]
        if not b:
            raise SystemExit("derleme yok")
        bid = b[0]["id"]
        istek("POST", f"/v1/betaGroups/{grup['id']}/relationships/builds", {"data": [{"type": "builds", "id": bid}]})
        istek("POST", "/v1/betaAppReviewSubmissions",
              {"data": {"type": "betaAppReviewSubmissions",
                        "relationships": {"build": {"data": {"type": "builds", "id": bid}}}}})
        print(f"[gönderildi] derleme {b[0]['attributes'].get('version')} ({bid}) dış beta incelemesine")
    return 0


if __name__ == "__main__":
    sys.exit(main())
