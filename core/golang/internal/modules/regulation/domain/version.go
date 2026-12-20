package domain

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

var (
	Missing    = apperr.New(apperr.KindNotFound, "regulation_version_not_found", "Версия не найдена")
	NoDocument = apperr.New(apperr.KindNotFound, "regulation_document_not_found", "Документ не найден")
	Storage    = apperr.New(apperr.KindUnavailable, "dependency_unavailable", "Хранилище недоступно").With(map[string]any{"dependency": "s3"})
)

type Document struct {
	ID, Title, Recipient, Code, Name, Type, Scope, Actor string
	Created, Updated                                     time.Time
	Published, Drafts                                    int32
}
type Version struct {
	ID, Doc, Label, Status, File, Format, Media, SHA, Key, Job, Index, Error, Message, Notes, Uploader, Publisher, Closer, Reason string
	Number, Attempt, Chunks, Pages                                                                                                int32
	Size                                                                                                                          int64
	From, Uploaded                                                                                                                time.Time
	To, Requested, Completed, Published, Closed                                                                                   *time.Time
}
type Issue struct {
	ID, Kind, Status, Recipient, Recommendation, Description, Actor, Resolution string
	At                                                                          time.Time
	Resolved                                                                    *time.Time
	Versions                                                                    []string
	Docs                                                                        map[string]string
}
type Result struct {
	Job, ID, Outcome, Index, SHA, Code, Message string
	Attempt, Chunks, Pages                      int32
	At                                          time.Time
}

func Allowed(status, action string) bool {
	switch action {
	case "publish":
		return status == "indexed"
	case "withdraw":
		return status == "published"
	case "reject":
		return status == "indexed" || status == "index_failed"
	case "retry":
		return status == "uploaded" || status == "index_failed"
	}
	return false
}

func Signature(format string, b []byte) bool {
	switch format {
	case "markdown":
		return utf8.Valid(b)
	case "pdf":
		return bytes.HasPrefix(b, []byte("%PDF-"))
	case "docx":
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return false
		}
		var types, doc bool
		for _, f := range z.File {
			types = types || f.Name == "[Content_Types].xml"
			doc = doc || f.Name == "word/document.xml"
		}
		return types && doc
	case "xml":
		d := xml.NewDecoder(bytes.NewReader(b))
		depth, roots := 0, 0
		for {
			v, e := d.Token()
			if errors.Is(e, io.EOF) {
				return depth == 0 && roots == 1
			}
			if e != nil {
				return false
			}
			switch x := v.(type) {
			case xml.Directive:
				return false
			case xml.StartElement:
				if depth == 0 {
					roots++
				}
				depth++
			case xml.EndElement:
				depth--
			case xml.CharData:
				if depth == 0 && len(bytes.TrimSpace(x)) > 0 {
					return false
				}
			}
		}
	}
	return false
}
