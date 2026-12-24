// Package docs встраивает статические OpenAPI-спецификации, которые отдаёт API.
// Спецификация и страница Swagger UI встраиваются в бинарник.
package docs

import _ "embed"

//go:embed v1/openapi.yaml
var V1OpenAPI []byte

// SwaggerUI содержит страницу интерактивной документации.
//
//go:embed swagger.html
var SwaggerUI []byte
