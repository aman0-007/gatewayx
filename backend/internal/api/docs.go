package api

import "net/http"

// Swagger UI is loaded from a pinned unpkg version with SRI hashes, so a
// changed or tampered file is refused by the browser.
const docsHTML = `<!doctype html>
<html><head><meta charset="utf-8"><title>GateWayX API docs</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui.css" integrity="sha384-wxLW6kwyHktdDGr6Pv1zgm/VGJh99lfUbzSn6HNHBENZlCN7W602k9VkGdxuFvPn" crossorigin="anonymous">
</head><body><div id="ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui-bundle.js" integrity="sha384-wmyclcVGX/WhUkdkATwhaK1X1JtiNrr2EoYJ+diV3vj4v6OC5yCeSu+yW13SYJep" crossorigin="anonymous"></script>
<script src="/docs/init.js"></script>
</body></html>`

const docsInit = `window.ui = SwaggerUIBundle({url: "/docs/openapi.yaml", dom_id: "#ui"});`

func (s *Server) docsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; script-src 'self' https://unpkg.com; style-src https://unpkg.com 'unsafe-inline'; img-src 'self' data:; connect-src 'self'")
	_, _ = w.Write([]byte(docsHTML))
}

func (s *Server) docsInitJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	_, _ = w.Write([]byte(docsInit))
}

func (s *Server) openapiSpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = w.Write(s.OpenAPI)
}
