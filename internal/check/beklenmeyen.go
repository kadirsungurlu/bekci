package check

import "encoding/json"

// jsonHas gövde bir JSON nesnesiyse ve verilen anahtarların hepsini
// içeriyorsa true döner (değer null olabilir). `{}` gibi boş ya da başka bir
// hizmetin yanıtını "çalışıyor" saymamak için kullanılır (SAĞLAM-1).
func jsonHas(body []byte, keys ...string) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil || m == nil {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}
