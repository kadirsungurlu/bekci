#!/usr/bin/env python3
"""App Store Connect meta verisi denetimi: karakter sınırları, zorunlu dosyalar, emoji.

Kullanım: python3 mobil/ios/ci/metadata/denetle.py   (sorun varsa çıkış 1)
Dosyalar: <dil>/<alan>.txt (tr, en-US). Sınırlar ASC'nin karakter sınırlarıdır.
"""
import pathlib
import re
import sys

KOK = pathlib.Path(__file__).resolve().parent
DILLER = ["tr", "en-US"]
SINIR = {
    "name": 30,
    "subtitle": 30,
    "description": 4000,
    "keywords": 100,
    "promotional_text": 170,
    "release_notes": 4000,
    "support_url": 255,
    "privacy_url": 255,
    "marketing_url": 255,
}
ISTEGE_BAGLI = {"review_notes": 4000}
URL_ALANLARI = {"support_url", "privacy_url", "marketing_url"}

# Emoji ve resimli semboller (CI'daki emoji yasağıyla aynı ruh).
EMOJI = re.compile(
    "[\U0001F000-\U0001FAFF\U00002600-\U000027BF\U0001F1E6-\U0001F1FF"
    "\U00002B00-\U00002BFF\U0000FE0F\U0000200D\U000020E3]"
)


def main() -> int:
    hatalar = []
    for dil in DILLER:
        for alan, sinir in {**SINIR, **ISTEGE_BAGLI}.items():
            yol = KOK / dil / f"{alan}.txt"
            if not yol.exists():
                if alan in SINIR:
                    hatalar.append(f"{dil}/{alan}.txt yok")
                continue
            metin = yol.read_text(encoding="utf-8").strip()
            n = len(metin)
            durum = "tamam" if 0 < n <= sinir else "HATA"
            print(f"{durum:5} {dil:6} {alan:17} {n:5}/{sinir}")
            if n == 0:
                hatalar.append(f"{dil}/{alan}.txt boş")
            if n > sinir:
                hatalar.append(f"{dil}/{alan}.txt {n} karakter, sınır {sinir}")
            if EMOJI.search(metin):
                hatalar.append(f"{dil}/{alan}.txt emoji içeriyor")
            if alan in URL_ALANLARI and not re.fullmatch(r"https://\S+", metin):
                hatalar.append(f"{dil}/{alan}.txt https:// adresi değil")
            if alan == "keywords":
                parcalar = metin.split(",")
                if any(p != p.strip() or not p for p in parcalar):
                    hatalar.append(f"{dil}/keywords.txt virgül çevresinde boşluk ya da boş öğe var")
                if "\n" in metin:
                    hatalar.append(f"{dil}/keywords.txt tek satır olmalı")
    # review_notes en az bir dilde olmalı.
    if not any((KOK / d / "review_notes.txt").exists() for d in DILLER):
        hatalar.append("review_notes.txt hiçbir dilde yok")
    # Ekran görüntüsü seçimi listesi biçimi.
    liste = KOK / "screenshots.txt"
    if liste.exists():
        for i, satir in enumerate(liste.read_text(encoding="utf-8").splitlines(), 1):
            if EMOJI.search(satir):
                hatalar.append(f"screenshots.txt:{i} emoji içeriyor")
    if hatalar:
        print("\n".join(["", "SORUNLAR:"] + hatalar))
        return 1
    print("\nmeta veri tamam")
    return 0


if __name__ == "__main__":
    sys.exit(main())
