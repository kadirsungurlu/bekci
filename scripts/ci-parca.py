#!/usr/bin/env python3
"""CI Go testlerini paralel parçalara böler (.github/workflows/imajlar.yml).

Kullanım:
  ci-parca.py calistir <sqlite|pg> <parça> <toplam> [go test bayrakları...]
  ci-parca.py denetle  <sqlite|pg> <toplam>

Birimler `go list ./...` çıktısından üretilir: her paket bir birimdir; BOL
tablosundaki ağır paketler test adına göre (adın CRC32'si mod k) k alt birime
ayrılır. Birimler ölçülmüş sürelerle (SURE, sn, -race, 2026-12-19 yeşil
çalışma 51200690710) en uzun ilk (LPT) yöntemiyle parçalara dağıtılır. Yeni
paket SURE'de yoksa 5 sn sayılır; yeni test adı kendi alt birimine kendiliğinden
girer. Böylece hiçbir paket ya da test parçaların dışında kalmaz; `denetle`
bunu ölçer (her paket tam bir parçada, bölünen paketlerde alt birim test
sayılarının toplamı = paketin test sayısı, boş alt birim yok).
"""
import os
import subprocess
import sys
import zlib

MOD = "github.com/kadirsungurlu/bekci/"
SURE = {
    "sqlite": {"internal/api": 1599, "internal/engine": 629, "internal/servers": 444,
               "internal/store": 425, "internal/notify": 142, "internal/check": 52,
               "internal/stats": 32, "internal/probe": 8},
    "pg": {"internal/api": 842, "internal/engine": 246, "internal/store": 234,
           "internal/servers": 175, "internal/check": 52, "internal/notify": 50,
           "internal/stats": 13, "internal/probe": 8},
}
BOL = {"sqlite": {"internal/api": 3, "internal/engine": 2}, "pg": {"internal/api": 2}}
VARSAYILAN = 5


def paketler():
    out = subprocess.run(["go", "list", "./..."], check=True, capture_output=True, text=True).stdout
    return sorted(p for p in out.split() if p)


def kisa(p):
    return p[len(MOD):] if p.startswith(MOD) else p


def birimler(db):
    """(ad, paket, alt, k, ağırlık) listesi; alt = None tüm paket."""
    b = []
    for p in paketler():
        s = SURE[db].get(kisa(p), VARSAYILAN)
        k = BOL[db].get(kisa(p), 1)
        if k == 1:
            b.append((kisa(p), p, None, 1, s))
        else:
            for i in range(k):
                b.append((f"{kisa(p)}#{i}", p, i, k, s / k))
    return b


def plan(db, toplam):
    yuk = [0.0] * toplam
    atama = [[] for _ in range(toplam)]
    for u in sorted(birimler(db), key=lambda u: (-u[4], u[0])):
        j = min(range(toplam), key=lambda j: (yuk[j], j))
        yuk[j] += u[4]
        atama[j].append(u)
    return atama, yuk


def testler(paket):
    out = subprocess.run(["go", "test", "-list", ".", paket], check=True,
                         capture_output=True, text=True).stdout
    adlar = [l.strip() for l in out.splitlines()
             if l.strip().startswith(("Test", "Benchmark", "Fuzz", "Example"))]
    if not adlar:
        sys.exit(f"{paket}: test listesi boş")
    return adlar


def alt_adlar(paket, alt, k, adlar=None):
    adlar = adlar if adlar is not None else testler(paket)
    return [a for a in adlar if zlib.crc32(a.encode()) % k == alt]


def calistir(db, parca, toplam, bayrak):
    atama, yuk = plan(db, toplam)
    benim = atama[parca]
    print(f"parça {parca + 1}/{toplam} ({db}), tahmini {int(yuk[parca])} sn: "
          + " ".join(u[0] for u in benim), flush=True)
    butun = [u[1] for u in benim if u[2] is None]
    hata = 0
    if butun:
        hata |= subprocess.run(["go", "test", *bayrak, *butun]).returncode
    for ad, p, alt, k, _ in benim:
        if alt is None:
            continue
        adlar = alt_adlar(p, alt, k)
        print(f"{ad}: {len(adlar)} test", flush=True)
        hata |= subprocess.run(["go", "test", *bayrak, "-run", "^(" + "|".join(adlar) + ")$", p]).returncode
    sys.exit(1 if hata else 0)


def denetle(db, toplam):
    atama, yuk = plan(db, toplam)
    tum = paketler()
    gorulen = {}
    for j, us in enumerate(atama):
        print(f"parça {j + 1}: ~{int(yuk[j])} sn: " + " ".join(u[0] for u in us))
        for u in us:
            gorulen.setdefault(u[1], []).append(u)
    sorun = []
    for p in tum:
        us = gorulen.get(p, [])
        if not us:
            sorun.append(f"{p}: hiçbir parçada yok")
            continue
        k = us[0][3]
        if k == 1:
            if len(us) != 1:
                sorun.append(f"{p}: {len(us)} parçada")
            continue
        if sorted(u[2] for u in us) != list(range(k)):
            sorun.append(f"{p}: alt birimler eksik/fazla")
            continue
        adlar = testler(p)
        sayilar = [len(alt_adlar(p, i, k, adlar)) for i in range(k)]
        print(f"{kisa(p)}: toplam {len(adlar)} test = parçalar {'+'.join(map(str, sayilar))}")
        if sum(sayilar) != len(adlar) or min(sayilar) == 0:
            sorun.append(f"{p}: parça toplamı {sum(sayilar)} != {len(adlar)} ya da boş parça")
    if len(gorulen) != len(tum):
        sorun.append("plan, go list dışında paket içeriyor")
    for s in sorun:
        print(f"::error::{s}")
    print(f"{db}: {len(tum)} paket, {toplam} parça, {'SORUN' if sorun else 'tam'}")
    sys.exit(1 if sorun else 0)


if __name__ == "__main__":
    a = sys.argv[1:]
    if len(a) >= 4 and a[0] == "calistir":
        calistir(a[1], int(a[2]), int(a[3]), a[4:])
    elif len(a) == 3 and a[0] == "denetle":
        denetle(a[1], int(a[2]))
    else:
        sys.exit(__doc__)
