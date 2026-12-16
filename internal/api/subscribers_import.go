package api

// Durum sayfası abone içe aktarma (ÜRÜN-63).
//
//	POST /api/status-pages/{id}/subscribers/import  {"csv","mode","lang"}
//
// KVKK kararı: varsayılan kip "confirm" çift onaydır; her yeni adres bekleyen
// abone olarak eklenir ve sayfanın kendi onay e-postasını alır (onaylamayan
// 7 gün sonra temizlenir, bildirim almaz). "consented" kipi adresleri onaylı
// ekler, e-posta gitmez: yalnız yönetici seçebilir ve önceden açık rıza
// alındığını beyan eder (ör. başka bir durum sayfası hizmetinden taşıma);
// işlem kaydına kip ve sayılar yazılır. Var olan adres atlanır, mevcut
// aboneye dokunulmaz. CSV: "email" başlıklı sütun, yoksa ilk sütun; ';' ve
// ',' ayraçları kabul edilir. İstek başına en çok subImportMax satır.

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

const (
	subImportMax = 1000
	// subImportGap onay e-postaları arasındaki bekleme (SMTP sunucusunu boğmamak için).
	subImportGap = 300 * time.Millisecond
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("POST /api/status-pages/{id}/subscribers/import", s.editor(s.importSubscribers))
	})
}

// subImportResult içe aktarma özeti.
type subImportResult struct {
	Added    int      `json:"added"`
	Existing int      `json:"existing"`
	Invalid  []string `json:"invalid"`
	Over     int      `json:"over_limit"`
	Mailed   int      `json:"mailed"`
	Mode     string   `json:"mode"`
}

// parseSubscriberCSV CSV'den küçük harfli, yinelenmeyen adresleri çıkarır;
// geçersiz hücreler invalid'e (en çok 20) yazılır.
func parseSubscriberCSV(text string) (emails, invalid []string, err error) {
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	first, _, _ := strings.Cut(text, "\n")
	cr := csv.NewReader(strings.NewReader(text))
	if strings.Count(first, ";") > strings.Count(first, ",") {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	col, row := 0, 0
	seen := map[string]bool{}
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		row++
		if row == 1 {
			hdr := -1
			for i, h := range rec {
				switch strings.ToLower(strings.TrimSpace(h)) {
				case "email", "e-mail", "e-posta", "eposta", "mail":
					hdr = i
				}
			}
			if hdr >= 0 {
				col = hdr
				continue
			}
		}
		if col >= len(rec) {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(rec[col], "'"))
		if raw == "" {
			continue
		}
		e, err := normalizeEmail(raw)
		if err != nil || e == "" {
			if len(invalid) < 20 {
				if len(raw) > 80 {
					raw = raw[:80]
				}
				invalid = append(invalid, raw)
			}
			continue
		}
		if !seen[e] {
			seen[e] = true
			emails = append(emails, e)
		}
	}
	return emails, invalid, nil
}

func (s *Server) importSubscribers(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		CSV  string `json:"csv"`
		Mode string `json:"mode"`
		Lang string `json:"lang"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	switch in.Mode {
	case "", "confirm":
		in.Mode = "confirm"
	case "consented":
		if userFrom(r).Role != store.RoleAdmin {
			writeError(w, http.StatusForbidden, "Onaylı ekleme yalnız yönetici içindir")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "Geçersiz kip")
		return
	}
	ctx := r.Context()
	p, err := s.store.GetPage(ctx, id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	mailer, ok := s.subscribable(ctx, p)
	if !ok {
		writeError(w, http.StatusConflict, "Sayfada abonelik kapalı, sayfa yayında değil ya da sistem e-postası yok")
		return
	}
	emails, invalid, err := parseSubscriberCSV(in.CSV)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CSV okunamadı: "+err.Error())
		return
	}
	if len(emails) == 0 {
		writeError(w, http.StatusBadRequest, "CSV'de geçerli e-posta adresi yok")
		return
	}
	if len(emails) > subImportMax {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Bir seferde en çok %d adres", subImportMax))
		return
	}
	lang := i18n.Or(p.Lang)
	if i18n.Valid(in.Lang) {
		lang = in.Lang
	}
	n, err := s.store.CountPageSubscribers(ctx, p.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	res := subImportResult{Invalid: invalid, Mode: in.Mode}
	if res.Invalid == nil {
		res.Invalid = []string{}
	}
	now := s.now()
	base := s.subscribeBase(r)
	type pendingMail struct {
		sub   store.PageSubscriber
		token string
	}
	var mails []pendingMail
	for _, email := range emails {
		_, err := s.store.PageSubscriberByEmail(ctx, p.ID, email)
		if err == nil {
			res.Existing++
			continue
		}
		if !errors.Is(err, store.ErrNotFound) {
			s.dbError(w, err)
			return
		}
		if n >= store.MaxPageSubscribers {
			res.Over++
			continue
		}
		token := randomToken(32)
		key := make([]byte, 32)
		rand.Read(key)
		sub := store.PageSubscriber{PageID: p.ID, Email: email, Lang: lang, BaseURL: base, CreatedAt: now.Unix(),
			ConfirmHash: hashToken(token), ConfirmExpires: now.Add(subConfirmLifetime).Unix(), ConfirmSentAt: now.Unix(),
			UnsubKey: hex.EncodeToString(key)}
		if err := s.store.CreatePageSubscriber(ctx, &sub); err != nil {
			res.Existing++ // aynı anda gelen abonelik (UNIQUE)
			continue
		}
		n++
		res.Added++
		if in.Mode == "consented" {
			if err := s.store.ConfirmPageSubscriber(ctx, sub.ID, sub.ConfirmHash, now.Unix()); err != nil {
				s.dbError(w, err)
				return
			}
			continue
		}
		mails = append(mails, pendingMail{sub, token})
	}
	if len(mails) > 0 {
		probe := mails[0].sub
		if !s.subBase(ctx, p, &probe) {
			s.log.Warn("abone içe aktarma: panelin güvenilir adresi yok, onay e-postası gitmedi (BASE_URL ayarlayın)", "sayfa", p.Slug)
			mails = nil
		}
	}
	res.Mailed = len(mails)
	if len(mails) > 0 {
		go func() {
			for i, m := range mails {
				if i > 0 {
					time.Sleep(subImportGap)
				}
				sub := m.sub
				if !s.subBase(context.Background(), p, &sub) {
					return
				}
				_, pageURL := subLinks(p, sub)
				subject, text, html := subConfirmMail(sub.Lang, p.Title, pageURL+"?abonelik=onay&t="+url.QueryEscape(m.token))
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				err := s.subMailer(ctx, mailer.Config, sub.Email, subject, text, html, nil)
				cancel()
				if err != nil {
					s.log.Error("içe aktarılan aboneye onay e-postası gönderilemedi", "sayfa", p.Slug, "hata", notify.SanitizeSendError("email", mailer.Config, err))
				}
			}
		}()
	}
	s.audit(r, store.User{}, "status_page.subscriber_import", "status_page", p.ID, p.Title,
		fmt.Sprintf("%s: +%d, var %d, geçersiz %d, sınır %d", in.Mode, res.Added, res.Existing, len(invalid), res.Over))
	writeJSON(w, http.StatusOK, res)
}
