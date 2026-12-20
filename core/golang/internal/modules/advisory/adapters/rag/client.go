package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/domain"
)

type Client struct {
	Base           string
	HTTP           *http.Client
	Answer, Search time.Duration
}
type source struct {
	ID                   string `json:"citation_id"`
	Document             string `json:"document_id"`
	Title, Version, Text string
	Path                 []string `json:"section_path"`
	Section              string   `json:"section_id"`
	Metadata             struct {
		Document       string `json:"document_id"`
		Version, Title string
		Label          string `json:"version_label"`
	}
}
type response struct {
	Request               string `json:"request_id"`
	Status, Answer, Model string
	Missing               []string `json:"missing_information"`
	Warnings              []string
	Sources, Hits         []source
	Recommendations       []struct {
		Action, Condition string
		Citations         []string
	}
}

func (c Client) Call(ctx context.Context, q domain.Query, search bool) (a domain.Answer, err error) {
	path, timeout := "answer", c.Answer
	if search {
		path, timeout = "search", c.Search
	}
	ctx, span := otel.Tracer("core").Start(ctx, "advisory.rag."+path)
	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, "Ошибка сервиса регламентов")
		}
		span.End()
	}()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body := map[string]any{"query": q.Text, "filters": map[string]string{"recipient_id": q.Code, "as_of": q.AsOf.Format(time.DateOnly)}, "top_k": q.Top}
	if q.Shipment != nil {
		body["shipment_context"] = q.Shipment
	}
	b, e := json.Marshal(body)
	if e != nil {
		return a, e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/v1/"+path, bytes.NewReader(b))
	if e != nil {
		return a, e
	}
	req.Header.Set("Content-Type", "application/json")
	r, e := c.HTTP.Do(req)
	if e != nil {
		return a, e
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode != http.StatusOK {
		return a, errors.New("RAG недоступен")
	}
	var v response
	if e = json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&v); e != nil {
		return a, e
	}
	if search {
		v.Status = "search_only"
		v.Answer = ""
		if len(v.Sources) == 0 {
			v.Sources = v.Hits
		}
	} else if v.Status != "answered" && v.Status != "insufficient_context" && v.Status != "conflicting_sources" {
		return a, errors.New("неизвестное состояние RAG")
	}
	a = domain.Answer{Request: v.Request, Text: v.Answer, Status: v.Status, Missing: v.Missing, Warnings: v.Warnings, Model: v.Model}
	for i, x := range v.Sources {
		if x.Version == "" {
			x.Version = x.Metadata.Version
		}
		if x.Title == "" {
			x.Title = x.Metadata.Title
		}
		if x.ID == "" && search {
			x.ID = fmt.Sprintf("C%d", i+1)
		}
		a.Citations = append(a.Citations, domain.Citation{ID: x.ID, Document: x.Metadata.Document, Version: x.Version, Label: x.Metadata.Label, Title: x.Title, Path: x.Path, Section: x.Section, Text: x.Text})
	}
	for _, x := range v.Recommendations {
		a.Actions = append(a.Actions, domain.Action{Description: x.Action, Condition: x.Condition, IDs: x.Citations})
	}
	return a, nil
}
