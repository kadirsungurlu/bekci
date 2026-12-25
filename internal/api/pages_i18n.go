package api

import (
	"fmt"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/backup"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Durum sayfası çok dilli içerik (ÜRÜN-49): sayfanın kendi dili dışındaki
// dillerde başlık/açıklama/alt bilgi. Ziyaretçinin dili (tarayıcı ya da
// ?lang=) çevirisi olan bir dilse arayüz o dilde ve o metinlerle çizilir;
// boş alan sayfanın kendi dilindeki metne düşer.

// cleanTranslations girdiyi doğrular: yalnız desteklenen diller, sayfanın
// kendi dili atılır, alanlar ana metinlerle aynı sınırlarda.
func cleanTranslations(in map[string]store.PageText, pageLang string) (map[string]store.PageText, error) {
	out := map[string]store.PageText{}
	for lang, t := range in {
		if !i18n.Valid(lang) {
			return nil, badInput("Çeviri dili tr veya en olmalı")
		}
		if lang == i18n.Or(pageLang) {
			continue
		}
		t = store.PageText{
			Title:       strings.TrimSpace(t.Title),
			Description: strings.TrimSpace(t.Description),
			Footer:      strings.TrimSpace(t.Footer),
		}
		if runes(t.Title) > 100 {
			return nil, badInput("Başlık 1-100 karakter olmalı")
		}
		if runes(t.Description) > 1000 {
			return nil, badInput("Açıklama en fazla 1000 karakter olabilir")
		}
		if runes(t.Footer) > 500 {
			return nil, badInput("Alt bilgi en fazla 500 karakter olabilir")
		}
		if !t.Empty() {
			out[lang] = t
		}
	}
	return out, nil
}

// publicTranslations genel görünüm için: sayfanın kendi dili ve boş
// çeviriler dışarıda; hiç yoksa nil (alan yazılmaz).
func publicTranslations(p store.StatusPage) map[string]store.PageText {
	var out map[string]store.PageText
	for lang, t := range p.Translations {
		if lang == i18n.Or(p.Lang) || t.Empty() || !i18n.Valid(lang) {
			continue
		}
		if out == nil {
			out = map[string]store.PageText{}
		}
		out[lang] = t
	}
	return out
}

// planPageExtras yedekteki görünüm/dil alanlarını düzenleyicinin
// denetimlerinden geçirir (ÜRÜN-49b); geçmeyen alan atılır ve not düşülür,
// sayfanın kendisi yine eklenir.
func planPageExtras(bp backup.Page, p *store.StatusPage, it *importItem) {
	if bp.CustomCSS != "" {
		if css, err := cleanCustomCSS(bp.CustomCSS); err != nil {
			it.Messages = append(it.Messages, "Özel CSS geçersiz; kaldırıldı")
		} else {
			p.CustomCSS = css
		}
	}
	if bp.Analytics != nil {
		if a, err := cleanAnalytics(bp.Analytics); err != nil {
			it.Messages = append(it.Messages, "Ziyaretçi analitiği ayarı geçersiz; kaldırıldı")
		} else {
			p.Analytics = a
		}
	}
	if len(bp.Translations) > 0 {
		if tr, err := cleanTranslations(bp.Translations, i18n.Or(bp.Lang)); err != nil {
			it.Messages = append(it.Messages, "Diğer dil metinleri geçersiz; kaldırıldı")
		} else {
			p.Translations = tr
		}
	}
	p.MembersOnly = bp.MembersOnly != nil && *bp.MembersOnly
	p.NoIndex = bp.NoIndex
	p.MaintRemindHours = 24
	if h := bp.MaintRemindHours; h != nil {
		p.MaintRemindHours = min(max(*h, 0), store.MaxMaintRemindHours)
		if p.MaintRemindHours != *h {
			it.Messages = append(it.Messages, fmt.Sprintf("Bakım hatırlatması %d saate çekildi", p.MaintRemindHours))
		}
	}
}

// cleanSectionTitles grup adının diğer dil karşılıklarını doğrular: yalnız
// desteklenen diller, en çok 100 karakter, boşlar atılır (ÜRÜN-49b).
func cleanSectionTitles(in map[string]string) (map[string]string, error) {
	var out map[string]string
	for lang, v := range in {
		if !i18n.Valid(lang) {
			return nil, badInput("Çeviri dili tr veya en olmalı")
		}
		v = strings.TrimSpace(v)
		if runes(v) > 100 {
			return nil, badInput("Grup adı en fazla 100 karakter olabilir")
		}
		if v != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[lang] = v
		}
	}
	return out, nil
}

// sectionTitlesFor sayfanın kendi dili dışındaki grup adı karşılıkları; yoksa nil.
func sectionTitlesFor(m map[string]string, pageLang string) map[string]string {
	var out map[string]string
	for lang, v := range m {
		if lang == i18n.Or(pageLang) || v == "" || !i18n.Valid(lang) {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[lang] = v
	}
	return out
}

// cleanAnnTranslations duyurunun diğer dil metnini doğrular (ÜRÜN-49c):
// yalnız desteklenen diller, ana metinle aynı sınırlar, boşlar atılır.
// Sayfanın dili burada bilinmez (duyuru birden çok sayfaya kopyalanabilir);
// genel görünüm sayfanın kendi dilini ayıklar.
func cleanAnnTranslations(in map[string]store.AnnouncementText) (map[string]store.AnnouncementText, error) {
	var out map[string]store.AnnouncementText
	for lang, t := range in {
		if !i18n.Valid(lang) {
			return nil, badInput("Çeviri dili tr veya en olmalı")
		}
		t = store.AnnouncementText{Title: strings.TrimSpace(t.Title), Body: strings.TrimSpace(t.Body)}
		if runes(t.Title) > 200 {
			return nil, badInput("Duyuru başlığı 1-200 karakter olmalı")
		}
		if runes(t.Body) > 5000 {
			return nil, badInput("Duyuru metni en fazla 5000 karakter olabilir")
		}
		if !t.Empty() {
			if out == nil {
				out = map[string]store.AnnouncementText{}
			}
			out[lang] = t
		}
	}
	return out, nil
}

// annTranslationsFor sayfanın kendi dili dışındaki duyuru metinleri; yoksa nil.
func annTranslationsFor(m map[string]store.AnnouncementText, pageLang string) map[string]store.AnnouncementText {
	var out map[string]store.AnnouncementText
	for lang, t := range m {
		if lang == i18n.Or(pageLang) || t.Empty() || !i18n.Valid(lang) {
			continue
		}
		if out == nil {
			out = map[string]store.AnnouncementText{}
		}
		out[lang] = t
	}
	return out
}
