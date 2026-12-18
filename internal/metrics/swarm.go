package metrics

import (
	"context"
	"sort"
	"time"
)

// SwarmService Docker Swarm servisinin kopya durumu (ÜRÜN-163). Yalnız Swarm
// yöneticisi olan düğümün ajanı gönderir; işçi düğümde liste gelmez.
type SwarmService struct {
	Name    string `json:"name"`
	Mode    string `json:"mode,omitempty"` // replicated | global | replicated-job | global-job
	Desired int    `json:"desired"`        // istenen görev sayısı
	Running int    `json:"running"`        // çalışan görev sayısı
}

// Missing istenen ile çalışan arasındaki eksik kopya (en az 0).
func (s SwarmService) Missing() int { return max(0, s.Desired-s.Running) }

// MaxSwarmServices örnekte taşınan en çok servis.
const MaxSwarmServices = 128

// swarmRetry yönetici olmayan ya da Swarm'sız düğümde yeniden deneme aralığı.
const swarmRetry = 5 * time.Minute

type swarmListItem struct {
	Spec struct {
		Name string `json:"Name"`
		Mode struct {
			Replicated    *struct{} `json:"Replicated"`
			Global        *struct{} `json:"Global"`
			ReplicatedJob *struct{} `json:"ReplicatedJob"`
			GlobalJob     *struct{} `json:"GlobalJob"`
		} `json:"Mode"`
	} `json:"Spec"`
	ServiceStatus *struct {
		RunningTasks uint64 `json:"RunningTasks"`
		DesiredTasks uint64 `json:"DesiredTasks"`
	} `json:"ServiceStatus"`
}

// swarmServices Swarm yöneticisinde servislerin istenen/çalışan görev
// sayılarını okur (Docker API 1.41+, GET /services?status=true). Docker yok,
// düğüm yönetici değil ya da Swarm kapalıysa nil (bilinmiyor) döner ve 5 dk
// yeniden denenmez; görev işleri (job) atlanır, bitince çalışan 0 olur.
func (c *Collector) swarmServices(ctx context.Context, now time.Time) *[]SwarmService {
	d := c.docker
	if d == nil || (d.sock != "" && !fileExists(d.sock)) || now.Before(c.swarmNext) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.opts.DockerTimeout)
	defer cancel()
	var list []swarmListItem
	if err := d.get(ctx, "/services?status=true", &list); err != nil {
		c.swarmNext = now.Add(swarmRetry) // 503: yönetici değil / Swarm yok
		return nil
	}
	out := swarmFrom(list)
	return &out
}

func swarmFrom(list []swarmListItem) []SwarmService {
	out := make([]SwarmService, 0, len(list))
	for _, it := range list {
		m := it.Spec.Mode
		var mode string
		switch {
		case m.ReplicatedJob != nil, m.GlobalJob != nil:
			continue
		case m.Global != nil:
			mode = "global"
		default:
			mode = "replicated"
		}
		if it.ServiceStatus == nil || it.Spec.Name == "" {
			continue // eski Docker (status yok): bilinmiyor
		}
		out = append(out, SwarmService{
			Name: it.Spec.Name, Mode: mode,
			Desired: int(min(it.ServiceStatus.DesiredTasks, 1<<20)),
			Running: int(min(it.ServiceStatus.RunningTasks, 1<<20)),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
