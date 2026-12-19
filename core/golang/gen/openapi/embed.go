// Package openapi встраивает объединённую OpenAPI-спецификацию HTTP API,
// сгенерированную protoc-gen-openapiv2 (см. core/contracts/buf.gen.yaml).
//
// Файл написан вручную и не удаляется целью proto-clean.
package openapi

import _ "embed"

// Spec — содержимое idf.swagger.json.
//
//go:embed idf.swagger.json
var Spec []byte
