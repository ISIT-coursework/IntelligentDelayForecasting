// Package openapi встраивает сгенерированную спецификацию API консоли правил телеметрии.
// Файл telemetry.swagger.json создаётся `make -C core proto-generate`; этот файл не удалять.
package openapi

import _ "embed"

// Spec — содержимое telemetry.swagger.json.
//
//go:embed telemetry.swagger.json
var Spec []byte
