package servers

import (
	"strings"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

// MetricSwarm Docker Swarm servisinde eksik kopya sayısı (istenen - çalışan;
// ÜRÜN-163). Yalnız Swarm yöneticisindeki ajan servis listesi gönderir.
// mount = servis adı süzgeci: tam ad ya da sonu * olan önek ("web_*");
// "" = tüm servisler, en çok eksiği olan servis konu olur.
const MetricSwarm = "swarm_replicas"

// worstSwarm süzgece uyan servislerden en çok kopyası eksik olanı döner.
// Uyan servis yoksa ok false.
func worstSwarm(list []metrics.SwarmService, filter string) (name string, missing float64, ok bool) {
	for _, s := range list {
		if !swarmMatch(s.Name, filter) {
			continue
		}
		v := float64(s.Missing())
		if !ok || v > missing || (v == missing && s.Name < name) {
			name, missing, ok = s.Name, v, true
		}
	}
	return
}

func swarmMatch(name, filter string) bool {
	if filter == "" || filter == name {
		return true
	}
	if p, found := strings.CutSuffix(filter, "*"); found {
		return strings.HasPrefix(name, p)
	}
	return false
}

// SwarmFilterValid süzgeç: 1-64 karakter; harf, rakam ve ._- ; sonda isteğe
// bağlı tek *.
func SwarmFilterValid(f string) bool {
	f = strings.TrimSuffix(f, "*")
	if f == "" || len(f) > 63 {
		return false
	}
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._-", r):
		default:
			return false
		}
	}
	return true
}
