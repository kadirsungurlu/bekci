package check

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// GraphQL denetimi (ÜRÜN-91): http türünde graphql_query doluysa istek
// POST {"query", "variables"} olarak gider. GraphQL sunucuları hatayı çoğu
// zaman HTTP 200 ile döndürür; bu yüzden kabul edilen kodda bile yanıttaki
// errors[] doluysa izleyici kapalı sayılır.

// GraphQLQueryMax sorgu ve değişken metni için üst sınır.
const GraphQLQueryMax = 64 << 10

func normalizeGraphQL(c *HTTPConfig) error {
	c.GraphQLQuery = strings.TrimSpace(c.GraphQLQuery)
	c.GraphQLVariables = strings.TrimSpace(c.GraphQLVariables)
	if c.GraphQLQuery == "" {
		c.GraphQLVariables = ""
		return nil
	}
	if len(c.GraphQLQuery) > GraphQLQueryMax || len(c.GraphQLVariables) > GraphQLQueryMax {
		return invalid("GraphQL sorgusu ve değişkenleri en fazla %d KB olabilir", GraphQLQueryMax>>10)
	}
	if c.GraphQLVariables != "" {
		var v map[string]any
		if err := json.Unmarshal([]byte(c.GraphQLVariables), &v); err != nil || v == nil {
			return invalid("GraphQL değişkenleri bir JSON nesnesi olmalı (ör. {\"id\": 1})")
		}
	}
	// GraphQL üzerinden HTTP: sorgu POST + JSON gövdeyle gider; düz gövde kullanılmaz.
	c.Method = "POST"
	c.Body = ""
	return nil
}

// graphQLBody istek gövdesini üretir (Normalize'dan geçmiş yapılandırma).
func graphQLBody(c *HTTPConfig) string {
	req := struct {
		Query     string          `json:"query"`
		Variables json.RawMessage `json:"variables,omitempty"`
	}{Query: c.GraphQLQuery}
	if c.GraphQLVariables != "" && json.Valid([]byte(c.GraphQLVariables)) {
		req.Variables = json.RawMessage(c.GraphQLVariables)
	}
	b, _ := json.Marshal(req)
	return string(b)
}

// graphQLErrors yanıtı denetler: JSON değilse ya da errors[] doluysa ileti
// döner (izleyici kapalı); sorun yoksa boş.
func graphQLErrors(body []byte) string {
	var r struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
			Path    []any  `json:"path"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &r); err != nil {
		return "GraphQL yanıtı JSON değil"
	}
	if len(r.Errors) > 0 {
		msg := strings.TrimSpace(r.Errors[0].Message)
		if msg == "" {
			msg = "?"
		}
		if utf8.RuneCountInString(msg) > 200 {
			msg = string([]rune(msg)[:200]) + "…"
		}
		if len(r.Errors) > 1 {
			return fmt.Sprintf("GraphQL hatası (%d): %s", len(r.Errors), msg)
		}
		return fmt.Sprintf("GraphQL hatası: %s", msg)
	}
	if len(r.Data) == 0 || string(r.Data) == "null" {
		return "GraphQL yanıtında data yok"
	}
	return ""
}
