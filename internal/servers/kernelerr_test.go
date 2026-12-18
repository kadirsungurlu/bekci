package servers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestKernelErrFilter(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{" mce , io_error,fs_error ", "", true},
		{"segfault,hung_task", "hung_task,segfault", true},
		{"io_error", "io_error", true},
		{"io_error,io_error", "", false},
		{"oom", "", false},
		{"io_error,", "", false},
	} {
		got, ok := NormalizeKernelErrFilter(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("%q: %q %v, beklenen %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if k := KernelErrKinds(""); len(k) != 3 {
		t.Fatalf("boş süzgeç: %v", k)
	}
	if k := KernelErrKinds("hung_task,segfault"); len(k) != 2 || k[0] != "hung_task" {
		t.Fatalf("süzgeç: %v", k)
	}
}

func TestKernelErrCount(t *testing.T) {
	ev := func(kind, subj string, n int) store.TimelineEvent {
		d, _ := json.Marshal(map[string]int{"count": n})
		return store.TimelineEvent{Kind: kind, Subject: subj, Data: d}
	}
	n, top := kernelErrCount([]store.TimelineEvent{
		ev("io_error", "sdb", 3), ev("fs_error", "sdb1", 1), ev("io_error", "sdb", 4),
		{Kind: "mce", Data: json.RawMessage(`{}`)},
	})
	if n != 9 || top != "sdb (io_error)" {
		t.Fatalf("n=%d top=%q", n, top)
	}
	if n, top := kernelErrCount(nil); n != 0 || top != "" {
		t.Fatalf("boş: %d %q", n, top)
	}
}

// Kural akışı: varsayılan ciddi tür kuralı io_error kaydıyla açılır (konu
// "sdb (io_error)"), segfault saymaz; pencere geçince kapanır.
func TestKernelErrRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(10))
	e.notif.take()
	var sev, soft *store.ServerAlert
	for _, a := range e.allRules() {
		if a.Metric == MetricKernelErr {
			a := a
			if a.Mount == "" {
				sev = &a
			} else {
				soft = &a
			}
		}
	}
	if sev == nil || !sev.Active || sev.Minutes != 10 || soft == nil || soft.Active || soft.Mount != "hung_task,segfault" {
		t.Fatalf("kernel_err varsayılanları: %+v %+v", sev, soft)
	}
	sendEv := func(ev ...metrics.HostEvent) {
		smp := metrics.Sample{Time: 1, Host: &metrics.Host{Hostname: "cp1", Threads: 4}, Stats: &metrics.Stats{}, Events: ev}
		if err := e.svc.Ingest(context.Background(), e.getProbe(), smp); err != nil {
			t.Fatal(err)
		}
		e.clock = e.clock.Add(time.Minute)
	}
	sendEv(metrics.HostEvent{Time: e.clock.Unix(), Kind: "segfault", Subject: "php-fpm", Count: 5})
	if got := e.notif.take(); len(got) != 0 {
		t.Fatalf("segfault ciddi kuralı açmamalı: %v", kinds(got))
	}
	sendEv(metrics.HostEvent{Time: e.clock.Unix(), Kind: "io_error", Subject: "sdb", Count: 2})
	got := e.notif.take()
	if len(got) != 1 || got[0].Kind != notify.KindServerAlert || got[0].Metric != MetricKernelErr || got[0].Mount != "sdb (io_error)" {
		t.Fatalf("io_error olayı bekleniyordu: %+v", got)
	}
	for range 11 {
		e.send(cpu(10))
	}
	got = e.notif.take()
	if len(got) != 1 || got[0].Kind != notify.KindServerResolved {
		t.Fatalf("pencere geçince düzelme bekleniyordu: %v", kinds(got))
	}
}
