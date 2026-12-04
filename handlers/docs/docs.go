// Package docs serves the OpenAPI document and a self-contained docs page.
// Laravel Go has no OpenAPI generator, so the document is maintained by hand
// and a test checks it against the registered routes.
package docs

import (
	_ "embed"
	"net/http"

	"go.laravel.com/web"
)

//go:embed openapi.json
var Document []byte

// OpenAPI serves /openapi.json.
func OpenAPI(*web.Request) *web.Response {
	return web.JSON(json(Document)).WithStatus(http.StatusOK)
}

type json []byte

// MarshalJSON returns the embedded document unchanged.
func (j json) MarshalJSON() ([]byte, error) { return j, nil }

const page = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>API docs</title>
<style>
body{font:15px/1.5 system-ui,sans-serif;margin:2rem auto;max-width:56rem;padding:0 1rem;color:#1c1c1c}
code{background:#f2f2f2;padding:.1rem .3rem;border-radius:3px}
li{margin:.25rem 0}
</style>
</head>
<body>
<h1>API docs</h1>
<p>The OpenAPI 3 document is served at <a href="/openapi.json"><code>/openapi.json</code></a>.</p>
<ul id="ops"><li>Loading operations…</li></ul>
<script>
fetch('/openapi.json').then(r => r.json()).then(doc => {
  const ops = document.getElementById('ops'); ops.textContent = '';
  for (const [path, item] of Object.entries(doc.paths))
    for (const [method, op] of Object.entries(item)) {
      const li = document.createElement('li');
      li.innerHTML = '<code></code> ';
      li.firstChild.textContent = method.toUpperCase() + ' ' + path;
      li.append(op.summary || '');
      ops.append(li);
    }
});
</script>
</body>
</html>
`

// Page serves /docs.
func Page(*web.Request) *web.Response {
	return web.HTML(page)
}
