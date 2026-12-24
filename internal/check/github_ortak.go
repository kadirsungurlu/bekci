package check

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// github_runners, github_workflow ve github_queue ortak parçaları.

// githubYapistir tarayıcıdan kopyalanan depo adresini (https://github.com/o/r,
// https://github.com/orgs/o, o/r, o/r.git) kuruluş ve depo adına ayırır.
// Ayrılamayan değer olduğu gibi döner; Normalize reddeder.
func githubYapistir(s string) (owner, repo string, ok bool) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "#")
	s, _, _ = strings.Cut(s, "?")
	if _, rest, tam := strings.Cut(s, "://"); tam {
		_, s, _ = strings.Cut(rest, "/")
		for _, on := range []string{"orgs/", "organizations/"} { // kuruluş sayfası: depo yok
			if o, kurulus := strings.CutPrefix(s, on); kurulus {
				o, _, _ = strings.Cut(o, "/")
				return o, "", o != ""
			}
		}
	} else if !strings.Contains(s, "/") {
		return "", "", false
	}
	p := strings.Split(strings.Trim(s, "/"), "/")
	owner = p[0]
	if len(p) > 1 {
		repo = strings.TrimSuffix(p[1], ".git")
	}
	return owner, repo, owner != ""
}

// githubAdlar kuruluş ve depo alanlarını düzeltir: ikisine de tam adres ya da
// "kuruluş/depo" yazılabilir. Depo alanındaki tam ad kuruluş alanını ezer.
func githubAdlar(owner, repo string) (string, string) {
	owner, repo = strings.TrimSpace(owner), strings.TrimSpace(repo)
	if o, r, ok := githubYapistir(owner); ok {
		owner = o
		if repo == "" {
			repo = r
		}
	}
	if o, r, ok := githubYapistir(repo); ok && r != "" {
		owner, repo = o, r
	}
	return owner, repo
}

// githubAPIAdresi boş adresi ve github.com sayfa adresini api.github.com yapar
// (github.com/repos/... 404 döner, ileti yanıltıcı olurdu).
func githubAPIAdresi(raw string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" {
		return githubAPIDefault, nil
	}
	u, err := url.Parse(s)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil {
		if h := strings.ToLower(u.Host); h == "github.com" || h == "www.github.com" {
			return githubAPIDefault, nil
		}
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", invalid("GitHub API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return s, nil
}

// githubIsAkisi iş akışı alanından dosya adını alır: .github/workflows/ci.yml
// ya da https://github.com/o/r/actions/workflows/ci.yml?query=... -> ci.yml
func githubIsAkisi(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "#")
	s, _, _ = strings.Cut(s, "?")
	return s[strings.LastIndex(s, "/")+1:]
}

// githubOku tek GET isteği atar; hata metni boşsa gövde 200 yanıtınındır.
// notFound 404 için kullanılacak iletidir.
func githubOku(ctx context.Context, client *http.Client, u, token, notFound string) ([]byte, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, describeErr(ctx, err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		return nil, describeErr(ctx, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, notFound
	case resp.StatusCode != http.StatusOK:
		return nil, githubStatus(resp.StatusCode, resp.Header.Get("Location"), b)
	case err != nil:
		return nil, describeErr(ctx, err)
	}
	return b, ""
}
