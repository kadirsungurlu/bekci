package metrics

import (
	"os"
	"strings"
)

// childEnv ajanın ortamını alt süreçler (apt, systemctl, ...) için ayıklar:
// ajan belirteci ve gizli görünen değişkenler (PROBE_*, *TOKEN*, *SECRET*,
// *PASSWORD*, *_KEY, DATABASE_URL) aktarılmaz. Vekil ve yerel ayarlar kalır.
func childEnv(extra ...string) []string {
	return append(filterEnv(os.Environ()), extra...)
}

func filterEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if secretEnvName(name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func secretEnvName(name string) bool {
	u := strings.ToUpper(name)
	if strings.HasPrefix(u, "PROBE_") || u == "DATABASE_URL" || strings.HasSuffix(u, "_KEY") {
		return true
	}
	for _, s := range []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD"} {
		if strings.Contains(u, s) {
			return true
		}
	}
	return false
}
