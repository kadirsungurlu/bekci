package engine

import (
	"context"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/notify"
)

func TestContentChange(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, nil)
	r := f.runnerFor(t, m.ID)
	step := func(hash, excerpt, mode string) {
		f.clock = f.clock.Add(time.Minute)
		res := up()
		res.Content = &check.ContentSum{Hash: hash, Excerpt: excerpt, Mode: mode}
		r.process(res)
	}
	step("a", "eski", "body") // ilk taban: bildirim yok
	step("a", "eski", "body")
	if len(f.n.kinds()) != 0 {
		t.Fatalf("taban için bildirim gitmemeli: %v", f.n.kinds())
	}
	step("b", "yeni", "body")
	if got := f.n.kinds(); len(got) != 1 || got[0] != notify.KindContentChange {
		t.Fatalf("içerik bildirimi bekleniyordu: %v", got)
	}
	ev := f.n.events[0]
	if ev.ContentOld != "eski" || ev.ContentNew != "yeni" || ev.Title() != "site: sayfa içeriği değişti" {
		t.Errorf("olay: %+v", ev)
	}
	if c, _ := f.st.MonitorContent(context.Background(), m.ID); c == nil || c.PrevExcerpt != "eski" || c.Excerpt != "yeni" || c.ChangedAt != f.clock.Unix() {
		t.Fatalf("26b önceki özet: %+v", c)
	}
	step("b", "yeni", "body") // aynı: tekrar yok
	step("c", "x", "re:ab")   // kip değişti: sessiz taban
	if len(f.n.kinds()) != 1 {
		t.Fatalf("tekrar ya da kip değişiminde bildirim gitmemeli: %v", f.n.kinds())
	}
	if c, _ := f.st.MonitorContent(context.Background(), m.ID); c == nil || c.PrevExcerpt != "" || c.ChangedAt != 0 {
		t.Fatalf("kip değişince taban sıfırlanmalı: %+v", c)
	}
	// Yeniden başlatma: taban veritabanından okunur, değişiklik kaçmaz.
	r2 := f.runnerFor(t, m.ID)
	f.clock = f.clock.Add(time.Minute)
	res := up()
	res.Content = &check.ContentSum{Hash: "d", Excerpt: "son", Mode: "re:ab"}
	r2.process(res)
	if got := f.n.kinds(); len(got) != 2 || f.n.events[1].ContentOld != "x" {
		t.Fatalf("yeniden başlatma sonrası değişiklik: %v", got)
	}
	c, err := f.st.MonitorContent(context.Background(), m.ID)
	if err != nil || c == nil || c.Hash != "d" || c.ChangedAt != f.clock.Unix() || c.PrevExcerpt != "x" {
		t.Fatalf("kayıt: %+v %v", c, err)
	}
}
