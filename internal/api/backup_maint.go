package api

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/backup"
	"github.com/kadirsungurlu/bekci/internal/maintenance"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Bakım pencerelerinin yedeğe girmesi (SAĞLAM-DEP6). Monitörler dosya içi
// kimlikle, etiketler ve sunucular adla bağlanır; aynı başlık ve takvimdeki
// pencere zaten varsa eklenmez (değiştir modu bakım pencerelerini silmez,
// bağları import_replace.go ada göre korur).

const maxImportMaint = 1000

// exportMaintenance bakım pencerelerini dosya biçimine çevirir.
func exportMaintenance(ms []store.Maintenance, tagName, serverName map[int64]string) []backup.Maintenance {
	out := make([]backup.Maintenance, 0, len(ms))
	for _, m := range ms {
		bm := backup.Maintenance{
			Title: m.Title, Description: m.Description, Active: m.Active, Strategy: m.Strategy, Timezone: m.Timezone,
			Start: m.Start, End: m.End, Weekdays: m.Weekdays, StartTime: m.StartTime, EndTime: m.EndTime,
			DateFrom: m.DateFrom, DateTo: m.DateTo, Cron: m.Cron, DurationMinutes: m.DurationMinutes,
			AllMonitors: m.AllMonitors, AllServers: m.AllServers,
		}
		if !m.AllMonitors {
			bm.MonitorIDs = append([]int64(nil), m.MonitorIDs...)
		}
		for _, id := range m.TagIDs {
			if n, ok := tagName[id]; ok {
				bm.Tags = append(bm.Tags, n)
			}
		}
		if !m.AllServers {
			for _, id := range m.ServerIDs {
				if n, ok := serverName[id]; ok {
					bm.Servers = append(bm.Servers, n)
				}
			}
		}
		out = append(out, bm)
	}
	return out
}

// maintDupKey kopya denetimi: başlık (büyük/küçük harf duyarsız) + takvim.
func maintDupKey(m store.Maintenance) string {
	wd := append([]int(nil), m.Weekdays...)
	sort.Ints(wd)
	return strings.Join([]string{strings.ToLower(strings.TrimSpace(m.Title)), m.Strategy, m.Timezone, m.Start, m.End,
		fmt.Sprint(wd), m.StartTime, m.EndTime, m.DateFrom, m.DateTo, m.Cron, fmt.Sprint(m.DurationMinutes)}, "\x00")
}

// planMaintenance dosyadaki bakım pencerelerini doğrular ve plana ekler.
// known: bu içe aktarmada bağlanabilecek monitör dosya kimlikleri.
func (s *Server) planMaintenance(ctx context.Context, pl *importPlan, in []backup.Maintenance, known map[int64]bool,
	tagRef func(name, value string) (store.ImportTagRef, error)) error {
	if len(in) == 0 {
		return nil
	}
	if len(in) > maxImportMaint {
		return importInputError(fmt.Sprintf("Dosyada en fazla %d bakım penceresi olabilir", maxImportMaint))
	}
	cur, err := s.store.ListMaintenance(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, m := range cur {
		seen[maintDupKey(m)] = true
	}
	servers, err := s.store.ListProbesOfKind(ctx, store.ProbeKindServer)
	if err != nil {
		return err
	}
	serverByName := map[string]int64{}
	for _, p := range servers {
		if _, ok := serverByName[p.Name]; !ok {
			serverByName[p.Name] = p.ID
		}
	}
	for _, bm := range in {
		it := importItem{Kind: "maintenance", Name: bm.Title}
		m := store.Maintenance{
			Title: bm.Title, Description: bm.Description, Active: bm.Active, Strategy: bm.Strategy, Timezone: bm.Timezone,
			Start: bm.Start, End: bm.End, Weekdays: bm.Weekdays, StartTime: bm.StartTime, EndTime: bm.EndTime,
			DateFrom: bm.DateFrom, DateTo: bm.DateTo, Cron: bm.Cron, DurationMinutes: bm.DurationMinutes,
			AllMonitors: bm.AllMonitors, AllServers: bm.AllServers,
		}
		// Bağlar Normalize'dan önce çözülür (hedefsiz pencere reddedilir);
		// etiketler yeni olabileceği için sırada yer tutucu kimlik taşır.
		im := store.ImportMaintenance{}
		lost := 0
		if !m.AllMonitors {
			for _, fid := range bm.MonitorIDs {
				if known[fid] {
					m.MonitorIDs = append(m.MonitorIDs, fid)
				} else {
					lost++
				}
			}
		}
		tagSeen := map[store.ImportRef]bool{}
		for _, name := range bm.Tags {
			ref, err := tagRef(name, "")
			if err != nil {
				lost++
			} else if !tagSeen[ref.Tag] {
				tagSeen[ref.Tag] = true
				im.Tags = append(im.Tags, ref.Tag)
				m.TagIDs = append(m.TagIDs, int64(len(im.Tags)))
			}
		}
		if lost > 0 {
			it.Messages = append(it.Messages, "Bazı monitör ya da etiketler dosyada yok; bakım penceresine bağlanmadı")
		}
		if !m.AllServers {
			missing := 0
			for _, name := range bm.Servers {
				if id, ok := serverByName[name]; ok {
					m.ServerIDs = append(m.ServerIDs, id)
				} else {
					missing++
				}
			}
			if missing > 0 {
				it.Messages = append(it.Messages, "Bazı sunucular bu kurulumda yok; ajanı bağladıktan sonra bakım penceresine ekleyin")
			}
		}
		if err := maintenance.Normalize(&m, s.now()); err != nil {
			var ve maintenance.ValidationError
			if !errors.As(err, &ve) {
				return err
			}
			it.Result, it.Messages = "skipped", append(it.Messages, err.Error())
			pl.sum.item(it)
			continue
		}
		key := maintDupKey(m)
		if seen[key] {
			it.Result, it.Messages = "existing", []string{"Aynı başlık ve takvimle bir bakım penceresi zaten var; eklenmedi"}
			pl.sum.item(it)
			continue
		}
		seen[key] = true
		m.TagIDs = nil
		im.Maint = m
		pl.data.Maintenance = append(pl.data.Maintenance, im)
		it.Result = "created"
		pl.sum.item(it)
	}
	return nil
}
