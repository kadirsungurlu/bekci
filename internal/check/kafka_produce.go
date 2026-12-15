package check

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"time"
)

// Kafka üretici denemesi: konunun 0. bölümüne tek kayıtlı bir kayıt grubu
// (magic 2) Produce v3-v8 (esnek olmayan) ile acks=1 olarak yazılır.

var crc32c = crc32.MakeTable(crc32.Castagnoli)

// kafkaRecordBatch tek kayıtlı, sıkıştırmasız, işlemsiz kayıt grubu.
func kafkaRecordBatch(value []byte, ts time.Time) []byte {
	rec := []byte{0}                   // attributes
	rec = binary.AppendVarint(rec, 0)  // timestamp delta
	rec = binary.AppendVarint(rec, 0)  // offset delta
	rec = binary.AppendVarint(rec, -1) // key = null
	rec = binary.AppendVarint(rec, int64(len(value)))
	rec = append(rec, value...)
	rec = binary.AppendVarint(rec, 0) // başlık yok

	ms := ts.UnixMilli()
	var body []byte                                        // attributes'tan sona: CRC32C kapsamı
	body = binary.BigEndian.AppendUint16(body, 0)          // attributes
	body = binary.BigEndian.AppendUint32(body, 0)          // last offset delta
	body = binary.BigEndian.AppendUint64(body, uint64(ms)) // first timestamp
	body = binary.BigEndian.AppendUint64(body, uint64(ms)) // max timestamp
	body = binary.BigEndian.AppendUint64(body, ^uint64(0)) // producer id -1
	body = binary.BigEndian.AppendUint16(body, 0xffff)     // producer epoch -1
	body = binary.BigEndian.AppendUint32(body, 0xffffffff) // base sequence -1
	body = binary.BigEndian.AppendUint32(body, 1)          // kayıt sayısı
	body = binary.AppendVarint(body, int64(len(rec)))
	body = append(body, rec...)

	var b []byte
	b = binary.BigEndian.AppendUint64(b, 0) // base offset
	b = binary.BigEndian.AppendUint32(b, uint32(4+1+4+len(body)))
	b = binary.BigEndian.AppendUint32(b, 0xffffffff) // partition leader epoch -1
	b = append(b, 2)                                 // magic
	b = binary.BigEndian.AppendUint32(b, crc32.Checksum(body, crc32c))
	return append(b, body...)
}

func (k *kafkaConn) produce(v kafkaVersions, topic string, now time.Time) error {
	ver := v.pick(0, 3, 8) // 3 = kayıt grubu, 9+ esnek kodlama
	if ver < 0 {
		return kafkaErr{"Broker'ın Produce sürümü desteklenmiyor"}
	}
	w := kafkaBuf{}
	w.i16(-1) // transactional id = null
	w.i16(1)  // acks
	w.i32(5000)
	w.i32(1)
	w.str(topic)
	w.i32(1)
	w.i32(0) // bölüm
	w.bytes(kafkaRecordBatch(fmt.Appendf(nil, "bekci deneme %d", now.Unix()), now))
	r, err := k.roundTrip(0, ver, w.b)
	if err != nil {
		return err
	}
	code := int16(-2)
	for i, n := 0, r.arr(); i < n && !r.bad; i++ {
		r.str()
		for j, pn := 0, r.arr(); j < pn && !r.bad; j++ {
			r.i32()
			c := r.i16()
			if code == -2 {
				code = c
			}
			r.take(8 + 8) // base offset, log append time
			if ver >= 5 {
				r.take(8) // log start offset
			}
			if ver >= 8 {
				for e, en := 0, r.arr(); e < en && !r.bad; e++ {
					r.i32()
					r.str()
				}
				r.str()
			}
		}
	}
	if r.bad || code == -2 {
		return errKafkaProto
	}
	switch code {
	case 0:
		return nil
	case 3:
		return kafkaErr{fmt.Sprintf("Konu bulunamadı: %s", topic)}
	case 6:
		return kafkaErr{"Bağlanılan broker bölümün lideri değil"}
	case 29:
		return kafkaErr{fmt.Sprintf("Konuya yazma yetkisi yok: %s", topic)}
	case 19, 20:
		return kafkaErr{"Yeterli eşleme yok (NOT_ENOUGH_REPLICAS)"}
	case 7:
		return kafkaErr{"Broker yazmayı zamanında onaylamadı"}
	}
	return kafkaErr{fmt.Sprintf("Produce hata kodu %d", code)}
}
