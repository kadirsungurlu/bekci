// Package apidocs OpenAPI belgesini ikiliye gömer (GET /api/openapi.json).
// Kaynak internal/apidocs/openapi.yaml elle yazılır; internal/api içindeki test her
// kayıtlı /api/ rotasının belgede ya da açıkça "iç" listesinde olduğunu denetler.
package apidocs

import _ "embed"

// OpenAPI internal/apidocs/openapi.yaml içeriği (YAML).
//
//go:embed openapi.yaml
var OpenAPI []byte

// ekler Pro gibi ek modüllerin kaydettiği OpenAPI parçaları (YAML). Parça
// `tags`, `paths` ve `components.<tür>` alanları taşır; GET /api/openapi.json
// bunları ana belgeye ekler (aynı yol/şema adı ana belgedekini ezmez).
var ekler [][]byte

// Ekle bir OpenAPI parçası kaydeder; init sırasında çağrılır.
func Ekle(yaml []byte) { ekler = append(ekler, yaml) }

// Ekler kayıtlı parçaların kopyasını döndürür.
func Ekler() [][]byte { return append([][]byte(nil), ekler...) }
