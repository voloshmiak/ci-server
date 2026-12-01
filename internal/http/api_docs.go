package http

import "net/http"

type APIDocs struct {
	page []byte
}

func NewAPIDocs() *APIDocs {
	return &APIDocs{page: docsPage("Flocci API", "/api/openapi.json")}
}

// @Summary     API Documentation
// @Tags        ApiDocs
// @Produce     html
// @Success     200  {string}  string  "HTML page"
// @Router      /docs [get]
func (d *APIDocs) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")

	if _, err := rw.Write(d.page); err != nil {
		logRequestError(r, "write response", err)
	}
}

func (d *APIDocs) Route() Route {
	return Route{Pattern: "GET /docs", Handler: d}
}

type APIOpenAPI struct {
	spec []byte
}

func NewAPIOpenAPI(spec string) *APIOpenAPI {
	return &APIOpenAPI{spec: []byte(spec)}
}

// @Summary     API Specification
// @Tags        ApiDocs
// @Produce     json
// @Success     200  {object}  object  "OpenAPI 2.0 specification"
// @Router      /openapi.json [get]
func (o *APIOpenAPI) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "application/json")

	if _, err := rw.Write(o.spec); err != nil {
		logRequestError(r, "write response", err)
	}
}

func (o *APIOpenAPI) Route() Route {
	return Route{Pattern: "GET /openapi.json", Handler: o}
}
