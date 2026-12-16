package engine

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// incomingServers D12 server_label eşlemesi: sunucu ajanının adı ya da
// bildirdiği host adı (küçük harf) -> sunucu kimliği. İki sunucuda aynı
// anahtar varsa belirsizdir, eşleşme yapılmaz.
type incomingServers map[string]int64

func (r *runner) incomingServerIndex(ctx context.Context, cfg check.IncomingConfig) incomingServers {
	if cfg.ServerLabel == nil || *cfg.ServerLabel == "" {
		return nil
	}
	list, err := r.e.store.ListProbesOfKind(ctx, store.ProbeKindServer)
	if err != nil {
		return nil // eşleme isteğe bağlı: olay yine açılır
	}
	return buildIncomingServers(list)
}

func buildIncomingServers(list []store.Probe) incomingServers {
	idx := incomingServers{}
	add := func(k string, id int64) {
		k = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(k)), ".")
		if k == "" {
			return
		}
		if old, ok := idx[k]; ok && old != id {
			idx[k] = 0 // belirsiz
			return
		}
		idx[k] = id
	}
	for _, p := range list {
		add(p.Name, p.ID)
		var h metrics.Host
		if p.HostInfo != "" && json.Unmarshal([]byte(p.HostInfo), &h) == nil {
			add(h.Hostname, p.ID)
		}
	}
	return idx
}

// match etiketlerden sunucu kimliği; yoksa 0.
func (idx incomingServers) match(cfg check.IncomingConfig, labels map[string]string) int64 {
	if len(idx) == 0 {
		return 0
	}
	h := cfg.ServerHost(labels)
	if h == "" {
		return 0
	}
	return idx[h]
}
