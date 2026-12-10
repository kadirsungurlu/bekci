package probe

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
)

// Mesh-2 yedek kanal dağıtımı (444): Main'e ulaşamayan yedek bildirici
// ajanın kendi göndereceği kanallar. GET /api/probe/mesh/channels yanıtı;
// kanal yapılandırması (webhook adresi, SMTP parolası) yalnız şifreli gider.
// Anahtar ajanın kendi belirtecinden türetilir (HKDF-SHA256); panel düz
// belirteci yalnız istek anında görür, veritabanındaki özetle çözülemez.

// MeshChannel bir yedek bildirim kanalı (şifre çözülmüş yük öğesi).
type MeshChannel struct {
	ID     int64           `json:"id"`
	Name   string          `json:"name"`
	Type   string          `json:"type"`
	Config json.RawMessage `json:"config"`
	Lang   string          `json:"lang,omitempty"`
}

// MeshChannelsResponse GET /api/probe/mesh/channels yanıtı. Version kalp atışı
// yanıtındaki channels_version ile aynıdır; Nonce + Data AES-256-GCM.
type MeshChannelsResponse struct {
	// Self isteği yapan ajanın kimliği (anahtar türetmede kullanılır; gizli değil).
	Self    int64  `json:"self,omitempty"`
	Version string `json:"version"`
	Nonce   []byte `json:"nonce"`
	Data    []byte `json:"data"`
}

const meshChannelsInfo = "bekci mesh channels v1 "

// ErrMeshChannelsKey yük bu belirteçle çözülemedi (yanlış belirteç ya da bozuk veri).
var ErrMeshChannelsKey = errors.New("mesh kanalları çözülemedi")

func meshChannelsAEAD(token string, probeID int64) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(token), nil, meshChannelsInfo+strconv.FormatInt(probeID, 10), 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// MeshChannelsVersion kanal listesinin sürüm özeti (sırası korunmuş JSON'dan).
// Belirteçle anahtarlanmaz: içerik ancak şifreli yükle birlikte anlam taşır,
// özet yalnız "değişti mi" sorusuna cevaptır. Boş liste "" değil, sabit özettir.
func MeshChannelsVersion(probeID int64, plain []byte) string {
	h := sha256.New()
	h.Write([]byte(meshChannelsInfo + strconv.FormatInt(probeID, 10) + "\x00"))
	h.Write(plain)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// SealMeshChannels kanalları ajanın belirteciyle şifreler.
func SealMeshChannels(token string, probeID int64, chans []MeshChannel) (MeshChannelsResponse, error) {
	if chans == nil {
		chans = []MeshChannel{}
	}
	plain, err := json.Marshal(chans)
	if err != nil {
		return MeshChannelsResponse{}, err
	}
	aead, err := meshChannelsAEAD(token, probeID)
	if err != nil {
		return MeshChannelsResponse{}, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return MeshChannelsResponse{}, err
	}
	ver := MeshChannelsVersion(probeID, plain)
	return MeshChannelsResponse{Self: probeID, Version: ver, Nonce: nonce, Data: aead.Seal(nil, nonce, plain, []byte(ver))}, nil
}

// OpenMeshChannels yükü çözer; sürüm ek doğrulanmış veridir (değiştirilemez).
func OpenMeshChannels(token string, probeID int64, r MeshChannelsResponse) ([]MeshChannel, error) {
	aead, err := meshChannelsAEAD(token, probeID)
	if err != nil {
		return nil, err
	}
	if len(r.Nonce) != aead.NonceSize() {
		return nil, ErrMeshChannelsKey
	}
	plain, err := aead.Open(nil, r.Nonce, r.Data, []byte(r.Version))
	if err != nil {
		return nil, ErrMeshChannelsKey
	}
	var out []MeshChannel
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, ErrMeshChannelsKey
	}
	return out, nil
}
