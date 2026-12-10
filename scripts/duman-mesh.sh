#!/bin/sh
# Mesh-2 duman testi (448): gerçek imajla panel (Main) + 3 kontrol noktası + sahte
# webhook alıcısı tek Docker ağında. Kopmalar ana makineden `nsenter -n iptables`
# ile kapsayıcının ağ ad alanında yapılır (imajda iptables gerekmez).
#   1) yol sorunu:  A <-> B arası düşürülür       -> "A > B arası bağlantı koptu (yol sorunu)"
#   2) düğüm:       C'nin tüm ağı düşürülür        -> "C genel erişim sorunu yaşıyor"
#   3) bölünme:     A,B -> Main ve C düşürülür     -> "Ağ bölündü", bileşen başına bir bildirim (Main + A/B'den yedek kanal)
#   4) Main durur:  panel durdurulur               -> yedek kanaldan TEK bildirim; panel dönünce yeniden bildirim yok,
#                                                    olay geçmişinde mesh_fallback kaydı,
#                                                    yedek kanala tek mesh_resolved
# Kullanım (root, Docker + iptables + nsenter): IMAJ=kadirsungurlu/bekci:duman sh scripts/duman-mesh.sh
# Oluşturduğu her şey bekci-mesh öneklidir ve sonda silinir. Süre ~4 dk.
set -eu
IMAJ=${IMAJ:-kadirsungurlu/bekci:duman}
SINK_IMAJ=${SINK_IMAJ:-node:24-alpine}
PORT=${DUMAN_PORT:-18090}
URL=http://127.0.0.1:$PORT
P=bekci-mesh
TMP=$(mktemp -d)
CJ=$TMP/cerez
H='X-Uptime: 1'
KUL=admin
SIF=meshduman123

temizle() {
	docker rm -f $P-main $P-a $P-b $P-c $P-sink >/dev/null 2>&1 || true
	docker volume rm $P-data >/dev/null 2>&1 || true
	docker network rm $P-net >/dev/null 2>&1 || true
	rm -rf "$TMP"
}
hata() {
	echo "HATA: $*" >&2
	for k in main a b c sink; do
		echo "--- $P-$k" >&2
		docker logs --tail 25 $P-$k 2>&1 | tail -25 >&2 || true
	done
	exit 1
}
trap temizle EXIT
temizle
mkdir -p "$TMP"

api() { # yöntem yol [gövde]
	curl -sf -b "$CJ" -c "$CJ" -H "$H" -H 'Content-Type: application/json' -X "$1" "$URL$2" ${3:+-d "$3"}
}
jget() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
pid() { docker inspect -f '{{.State.Pid}}' "$1"; }
ip() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1"; }
ipt() { # kapsayıcı iptables kuralı...
	_ik=$1
	shift
	nsenter -t "$(pid "$_ik")" -n iptables "$@"
}
dusur() { # kapsayıcı hedef-ip: iki yön
	ipt "$1" -I INPUT -s "$2" -j DROP
	ipt "$1" -I OUTPUT -d "$2" -j DROP
}
onar() {
	for k in a b c; do
		ipt $P-$k -F INPUT 2>/dev/null || true
		ipt $P-$k -F OUTPUT 2>/dev/null || true
	done
}
mesajlar() { docker logs $P-sink 2>/dev/null | grep -c '^GELDI ' || true; }
# bekle_metin ifade süre: alıcıda ifade görünene kadar bekler
bekle_metin() {
	for _ in $(seq 1 "$2"); do
		docker logs $P-sink 2>/dev/null | grep -q -- "$1" && return 0
		sleep 1
	done
	hata "bildirim gelmedi: $1"
}
olay_kapali() { # açık mesh olayı kalmayana kadar bekle
	for _ in $(seq 1 90); do
		n=$(api GET '/api/incidents?limit=50' | jget "sum(1 for i in (d if isinstance(d,list) else d.get('items',[])) if i.get('kind')=='mesh' and not i.get('resolved_at'))")
		[ "$n" = 0 ] && return 0
		sleep 1
	done
	hata "mesh olayı kapanmadı"
}

echo "== kurulum"
docker network create $P-net >/dev/null
docker run -d --name $P-sink --network $P-net "$SINK_IMAJ" node -e '
require("http").createServer((q,s)=>{let b="";q.on("data",c=>b+=c);q.on("end",()=>{console.log("GELDI "+new Date().toISOString()+" "+b.replace(/\n/g," "));s.end("ok")})}).listen(9000)' >/dev/null
docker run -d --name $P-main --network $P-net -p 127.0.0.1:$PORT:8080 -v $P-data:/data "$IMAJ" >/dev/null
for _ in $(seq 1 90); do
	[ "$(curl -s -o /dev/null -w '%{http_code}' "$URL/healthz" || true)" = 200 ] && break
	sleep 1
done
api POST /api/auth/setup "{\"username\":\"$KUL\",\"password\":\"$SIF\"}" >/dev/null || hata kurulum
api POST /api/auth/login "{\"username\":\"$KUL\",\"password\":\"$SIF\"}" >/dev/null || hata giriş
# Hızlı zamanlama: ping 1 sn, eşik 3, panel 1 sn (çarpım >= 3 sn kuralı)
api GET /api/settings | python3 -c "
import json,sys; d=json.load(sys.stdin); d.update(mesh_ping_sec=1, mesh_loss_threshold=3, probe_panel_sec=1)
open('$TMP/ayar.json','w').write(json.dumps(d))"
api PUT /api/settings "$(cat "$TMP/ayar.json")" >/dev/null || hata ayar
KANAL=$(api POST /api/notifications '{"name":"Duman webhook","type":"webhook","active":true,"fallback":true,"config":{"url":"http://'$P'-sink:9000/","method":"POST"}}' | jget "d['id']") || hata kanal
for k in a b c; do
	ad="Mesh $(echo $k | tr a-z A-Z)"
	api POST /api/probes "{\"name\":\"$ad\"}" >"$TMP/$k.json" || hata "kontrol noktası $k"
	id=$(jget "d['probe']['id']" <"$TMP/$k.json")
	tok=$(jget "d['token']" <"$TMP/$k.json")
	api PUT /api/probes/$id "{\"name\":\"$ad\",\"notify_offline\":true,\"notification_ids\":[$KANAL],\"fallback_notifier\":true}" >/dev/null || hata "nokta ayarı $k"
	docker run -d --name $P-$k --network $P-net -e PROBE_SERVER=http://$P-main:8080 -e PROBE_TOKEN="$tok" \
		-e PROBE_STATE_DIR=/tmp -e PROBE_ALLOW_INSECURE=1 "$IMAJ" probe >/dev/null
done
echo "   noktaların çevrimiçi olması ve mesh ısınması bekleniyor"
for _ in $(seq 1 90); do
	n=$(api GET /api/probes | jget "sum(1 for p in (d if isinstance(d,list) else d.get('items',[])) if p.get('online'))")
	[ "$n" = 3 ] && break
	sleep 1
done
[ "$n" = 3 ] || hata "3 nokta çevrimiçi olmadı ($n)"
sleep 20
A=$(ip $P-a) B=$(ip $P-b) C=$(ip $P-c) M=$(ip $P-main)
[ "$(mesajlar)" = 0 ] || hata "ısınmada beklenmeyen bildirim"

echo "== 1) yol sorunu (A <-> B)"
dusur $P-a "$B"
bekle_metin "arası bağlantı koptu (yol sorunu)" 60
onar
bekle_metin "bağlantıları düzeldi" 60
olay_kapali

echo "== 2) düğüm sorunu (C tamamen kopuk)"
ipt $P-c -I INPUT ! -i lo -j DROP
ipt $P-c -I OUTPUT ! -o lo -j DROP
bekle_metin "Mesh C genel erişim sorunu" 60
onar
sleep 30
olay_kapali

echo "== 3) bölünme ([A,B] | [Main,C])"
once=$(mesajlar)
for k in a b; do
	dusur $P-$k "$M"
	dusur $P-$k "$C"
done
bekle_metin "Mesaj sahibi: Mesh A" 60
sleep 10
yeni=$(docker logs $P-sink 2>/dev/null | tail -n +"$((once + 1))")
ana=$(echo "$yeni" | grep '"event":"mesh"' | grep -c 'Mesaj sahibi: Ana sunucu' || true)
yedek=$(echo "$yeni" | grep '"event":"mesh"' | grep -c 'Mesaj sahibi: Mesh [AB]' || true)
[ "$ana" = 1 ] && [ "$yedek" = 1 ] || hata "bölünmede bileşen başına bir bildirim beklenirdi: Main $ana, yedek $yedek"
# 448b: Main A-B bağını iki ucun son raporlarından bilir (engine lastKnownUp);
# 448c: lider (A/B) eşlerin ping yüküyle bildirdiği görünümden C -> Main'i bilir.
# İki bildirimde de yorum "Ağ bölündü" olmalı.
for sahip in 'Ana sunucu' 'Mesh [AB]'; do
	if ! echo "$yeni" | grep '"event":"mesh"' | grep "Mesaj sahibi: $sahip" | grep -q 'Ağ bölündü'; then
		[ "${BOLUNME_ZORUNLU:-1}" = 1 ] && hata "bölünme yorumu yok ($sahip)"
		echo "   UYARI: '$sahip' bildiriminde 'Ağ bölündü' gelmedi (BOLUNME_ZORUNLU=0)"
	fi
done
onar
sleep 30
olay_kapali

echo "== 4) Main durdu: yedek kanaldan tek bildirim"
docker stop $P-main >/dev/null
once=$(mesajlar)
sleep 60
gelen=$(($(mesajlar) - once))
[ "$gelen" = 1 ] || hata "Main kapalıyken tek bildirim beklenirdi, gelen: $gelen"
docker start $P-main >/dev/null
for _ in $(seq 1 90); do
	[ "$(curl -s -o /dev/null -w '%{http_code}' "$URL/healthz" || true)" = 200 ] && break
	sleep 1
done
api POST /api/auth/login "{\"username\":\"$KUL\",\"password\":\"$SIF\"}" >/dev/null || hata "yeniden giriş"
once=$(mesajlar)
sleep 45 # outbox yüklenir, kesinti bekleme süresi geçer
yeni=$(docker logs $P-sink 2>/dev/null | tail -n +"$((once + 1))" | grep -v 'düzeldi' | grep -c '^GELDI ' || true)
[ "$yeni" = 0 ] || hata "Main dönünce çift bildirim: $yeni"
# 446-kalan: Main'in görmediği kesinti kapanmış olay olarak yazılınca yedek
# kanala TEK "düzeldi" (mesh_resolved) gider.
duz=0
for _ in $(seq 1 90); do
	duz=$(docker logs $P-sink 2>/dev/null | tail -n +"$((once + 1))" | grep '^GELDI ' | grep -c '"event":"mesh_resolved"' || true)
	[ "$duz" -ge 1 ] && break
	sleep 1
done
sleep 10 # ikinci bir düzeldi gelirse yakalansın
duz=$(docker logs $P-sink 2>/dev/null | tail -n +"$((once + 1))" | grep '^GELDI ' | grep -c '"event":"mesh_resolved"' || true)
[ "$duz" = 1 ] || hata "Main dönünce yedek kanala tek 'düzeldi' beklenirdi, gelen: $duz"
api GET '/api/incidents?limit=20' >"$TMP/olaylar.json"
oid=$(jget "max([i['id'] for i in (d if isinstance(d,list) else d.get('items',[])) if i.get('kind')=='mesh'] or [0])" <"$TMP/olaylar.json")
[ "$oid" != 0 ] || hata "Main kapalı kesintisi olay olarak yazılmadı"
api GET /api/incidents/$oid | grep -q mesh_fallback || hata "olayda mesh_fallback kaydı yok"

echo "TAMAM: mesh duman testi geçti"
