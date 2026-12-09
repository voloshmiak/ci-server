package http

import (
	"fmt"
	"net/http"
)

const (
	scalarScriptURL  = "https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.87.1"
	docsPageTemplate = `<!DOCTYPE html>
<html>
  <head>
    <title>%s</title>
    <meta charset="utf-8" />
    <style>body { margin: 0; }</style>
  </head>
  <body>
    <script id="api-reference" data-url="%s"></script>
    <script src="%s"></script>
  </body>
</html>
`
)

func docsPage(title, specURL string) []byte {
	return fmt.Appendf(nil, docsPageTemplate, title, specURL, scalarScriptURL)
}

type SchedulerDocs struct {
	page []byte
}

func NewSchedulerDocs() *SchedulerDocs {
	return &SchedulerDocs{page: docsPage("Flocci Scheduler API", "/api/scheduler/openapi.json")}
}

// @Summary     API Documentation
// @Tags        SchedulerDocs
// @Produce     html
// @Success     200  {string}  string  "HTML page"
// @Router      /scheduler/docs [get]
func (d *SchedulerDocs) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")

	if _, err := rw.Write(d.page); err != nil {
		logRequestError(r, "write response", err)
	}
}

func (d *SchedulerDocs) Route() Route {
	return Route{
		Pattern: "GET /scheduler/docs",
		Handler: d,
	}
}

type SchedulerOpenAPI struct {
	spec []byte
}

func NewSchedulerOpenAPI(spec string) *SchedulerOpenAPI {
	return &SchedulerOpenAPI{spec: []byte(spec)}
}

// @Summary     API Specification
// @Tags        SchedulerDocs
// @Produce     json
// @Success     200  {object}  object  "OpenAPI 2.0 specification"
// @Router      /scheduler/openapi.json [get]
func (o *SchedulerOpenAPI) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "application/json")

	if _, err := rw.Write(o.spec); err != nil {
		logRequestError(r, "write response", err)
	}
}

func (o *SchedulerOpenAPI) Route() Route {
	return Route{
		Pattern: "GET /scheduler/openapi.json",
		Handler: o,
	}
}
