//go:build integration || e2e

package integration

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/adapters/rag"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/domain"
)

type catalog struct {
	app.Regulations
	app.Recipients
}

func (catalog) Allowed(context.Context, string, time.Time) (map[string]string, error) {
	return map[string]string{"version1": "doc1"}, nil
}

func (catalog) Recipient(context.Context, string) (string, string, error) { return "CLIENT", "", nil }

type questions struct{ app.Store }

func (questions) Ask(context.Context, domain.Query, domain.Answer) error { return nil }
func TestRAG(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, e := io.ReadAll(r.Body)
		if e != nil || strings.Contains(string(b), "internal-recipient") || !strings.Contains(string(b), `"recipient_id":"CLIENT"`) {
			t.Error("некорректный фильтр")
		}
		if r.URL.Path == "/v1/answer" {
			w.WriteHeader(503)
			return
		}
		if r.URL.Path != "/v1/search" {
			t.Error(r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"hits":[{"metadata":{"document_id":"doc1","version":"version1"},"text":"Порядок приёмки"},{"metadata":{"document_id":"doc1","version":"old"},"text":"Архив"}]}`)
	}))
	defer server.Close()
	svc := app.Service{Recipients: catalog{}, Regulations: catalog{}, DB: questions{}, RAG: rag.Client{HTTP: server.Client(), Base: server.URL, Answer: time.Second, Search: time.Second}}
	q := domain.Query{Recipient: "internal-recipient", Text: "Как перенести визит?", AsOf: time.Now()}
	a, e := svc.Ask(t.Context(), q, false)
	check(t, e)
	if a.Status != "search_only" || a.Text != "" || a.Discarded != 1 || len(a.Citations) != 1 || a.Citations[0].Text != "Порядок приёмки" {
		t.Fatal(a)
	}
	server.Close()
	a, e = svc.Ask(t.Context(), q, false)
	check(t, e)
	if a.Status != "unavailable" || len(a.Citations) != 0 {
		t.Fatal(a)
	}
}
