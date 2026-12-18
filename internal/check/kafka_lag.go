package check

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
)

// Kafka tüketici grubu gecikmesi: FindCoordinator ile grubun koordinatörü
// bulunur, OffsetFetch ile konu bölümlerinin kayıtlı ofsetleri, ListOffsets
// ile her bölümün liderinden son ofset (yüksek su işareti) alınır.
// Gecikme = son - kayıtlı; kayıtlı ofseti olmayan bölüm toplama girmez.

type kafkaLag struct {
	total, worst           int64
	worstPart              int32
	committed, uncommitted int
}

func (r *kafkaRd) i64() int64 { return int64(binary.BigEndian.Uint64(r.take(8))) }

// kafkaConnTo addr bağlı broker'sa var olan bağlantıyı, değilse yeni bağlantı
// (TLS + SASL) döndürür; kapat her durumda çağrılabilir.
func kafkaConnTo(ctx context.Context, c KafkaConfig, k *kafkaConn, vers kafkaVersions, used, addr string) (*kafkaConn, kafkaVersions, func(), error) {
	if addr == used {
		return k, vers, func() {}, nil
	}
	conn, err := kafkaDial(ctx, addr, c)
	if err != nil {
		return nil, nil, nil, kafkaErr{fmt.Sprintf("%s adresine bağlanılamadı: %s", addr, describeErr(ctx, err))}
	}
	nk := &kafkaConn{c: conn, r: bufio.NewReader(conn)}
	nv, err := nk.setup(c)
	if err != nil {
		conn.Close()
		return nil, nil, nil, err
	}
	return nk, nv, func() { conn.Close() }, nil
}

func kafkaGroupLag(ctx context.Context, c KafkaConfig, k *kafkaConn, vers kafkaVersions, used string, md kafkaMeta) (kafkaLag, error) {
	var lag kafkaLag
	parts := make([]int32, 0, len(md.leaders))
	for p := range md.leaders {
		parts = append(parts, p)
	}
	caddr, err := k.findCoordinator(vers, c.Group)
	if err != nil {
		return lag, err
	}
	ck, cv, kapat, err := kafkaConnTo(ctx, c, k, vers, used, caddr)
	if err != nil {
		return lag, err
	}
	committed, err := ck.offsetFetch(cv, c.Group, c.Topic, parts)
	kapat()
	if err != nil {
		return lag, err
	}
	// son ofsetler: lider başına tek ListOffsets
	byLeader := map[int32][]int32{}
	for p, l := range md.leaders {
		if off, ok := committed[p]; ok && off >= 0 {
			byLeader[l] = append(byLeader[l], p)
		} else {
			lag.uncommitted++
		}
	}
	for l, ps := range byLeader {
		addr, ok := md.addrs[l]
		if !ok {
			return lag, kafkaErr{fmt.Sprintf("Bölüm liderinin adresi bilinmiyor (broker %d)", l)}
		}
		lk, lv, kapat, err := kafkaConnTo(ctx, c, k, vers, used, addr)
		if err != nil {
			return lag, err
		}
		ends, err := lk.listOffsets(lv, c.Topic, ps)
		kapat()
		if err != nil {
			return lag, err
		}
		for _, p := range ps {
			end, ok := ends[p]
			if !ok {
				return lag, errKafkaProto
			}
			d := max(end-committed[p], 0)
			lag.committed++
			lag.total += d
			if lag.committed == 1 || d > lag.worst {
				lag.worst, lag.worstPart = d, p
			}
		}
	}
	return lag, nil
}

func (k *kafkaConn) findCoordinator(v kafkaVersions, group string) (string, error) {
	ver := v.pick(10, 0, 2) // 3+ esnek kodlama
	if ver < 0 {
		return "", kafkaErr{"Broker'ın FindCoordinator sürümü desteklenmiyor"}
	}
	w := kafkaBuf{}
	w.str(group)
	if ver >= 1 {
		w.b = append(w.b, 0) // key_type = grup
	}
	r, err := k.roundTrip(10, ver, w.b)
	if err != nil {
		return "", err
	}
	if ver >= 1 {
		r.i32() // throttle
	}
	code := r.i16()
	if ver >= 1 {
		r.str() // error_message
	}
	r.i32() // node id
	host := r.str()
	port := r.i32()
	if r.bad {
		return "", errKafkaProto
	}
	if code != 0 {
		return "", kafkaGroupErr(code)
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port))), nil
}

func kafkaGroupErr(code int16) error {
	switch code {
	case 14, 15, 16:
		return kafkaErr{fmt.Sprintf("Grup koordinatörü hazır değil (kod %d)", code)}
	case 30:
		return kafkaErr{"Tüketici grubuna erişim yetkisi yok"}
	case 29:
		return kafkaErr{"Konuya erişim yetkisi yok"}
	}
	return kafkaErr{fmt.Sprintf("Grup hata kodu %d", code)}
}

// offsetFetch bölüm -> kayıtlı ofset (-1 = kayıt yok).
func (k *kafkaConn) offsetFetch(v kafkaVersions, group, topic string, parts []int32) (map[int32]int64, error) {
	ver := v.pick(9, 1, 5) // 6+ esnek kodlama
	if ver < 0 {
		return nil, kafkaErr{"Broker'ın OffsetFetch sürümü desteklenmiyor"}
	}
	w := kafkaBuf{}
	w.str(group)
	w.i32(1)
	w.str(topic)
	w.i32(int32(len(parts)))
	for _, p := range parts {
		w.i32(p)
	}
	r, err := k.roundTrip(9, ver, w.b)
	if err != nil {
		return nil, err
	}
	if ver >= 3 {
		r.i32() // throttle
	}
	out := map[int32]int64{}
	var perr int16
	for i, n := 0, r.arr(); i < n && !r.bad; i++ {
		name := r.str()
		for j, pn := 0, r.arr(); j < pn && !r.bad; j++ {
			idx := r.i32()
			off := r.i64()
			if ver >= 5 {
				r.i32() // leader epoch
			}
			r.str() // metadata
			code := r.i16()
			if name != topic {
				continue
			}
			if code != 0 && perr == 0 {
				perr = code
			}
			out[idx] = off
		}
	}
	var top int16
	if ver >= 2 {
		top = r.i16()
	}
	if r.bad {
		return nil, errKafkaProto
	}
	if top != 0 {
		return nil, kafkaGroupErr(top)
	}
	if perr != 0 {
		return nil, kafkaGroupErr(perr)
	}
	return out, nil
}

// listOffsets bölüm -> son ofset (bölüm liderine gönderilmeli).
func (k *kafkaConn) listOffsets(v kafkaVersions, topic string, parts []int32) (map[int32]int64, error) {
	ver := v.pick(2, 1, 5) // 6+ esnek kodlama
	if ver < 0 {
		return nil, kafkaErr{"Broker'ın ListOffsets sürümü desteklenmiyor"}
	}
	w := kafkaBuf{}
	w.i32(-1) // replica id
	if ver >= 2 {
		w.b = append(w.b, 0) // isolation_level = read_uncommitted
	}
	w.i32(1)
	w.str(topic)
	w.i32(int32(len(parts)))
	for _, p := range parts {
		w.i32(p)
		if ver >= 4 {
			w.i32(-1) // current leader epoch
		}
		w.b = binary.BigEndian.AppendUint64(w.b, ^uint64(0)) // -1 = son
	}
	r, err := k.roundTrip(2, ver, w.b)
	if err != nil {
		return nil, err
	}
	if ver >= 2 {
		r.i32() // throttle
	}
	out := map[int32]int64{}
	for i, n := 0, r.arr(); i < n && !r.bad; i++ {
		name := r.str()
		for j, pn := 0, r.arr(); j < pn && !r.bad; j++ {
			idx := r.i32()
			code := r.i16()
			r.i64() // timestamp
			off := r.i64()
			if ver >= 4 {
				r.i32() // leader epoch
			}
			if name != topic {
				continue
			}
			switch code {
			case 0:
				out[idx] = off
			case 6:
				return nil, kafkaErr{"Bağlanılan broker bölümün lideri değil"}
			case 29:
				return nil, kafkaErr{fmt.Sprintf("Konuya erişim yetkisi yok: %s", topic)}
			default:
				return nil, kafkaErr{fmt.Sprintf("ListOffsets hata kodu %d", code)}
			}
		}
	}
	if r.bad {
		return nil, errKafkaProto
	}
	return out, nil
}
