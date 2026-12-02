package androidapp

import (
	"embed"
	"fmt"
	"net/http"
	"strings"

	"pureagent/web"
)

//go:embed android.js android.css
var mobileFiles embed.FS

const origin = "https://mygo.localhost"

func withMobileFiles(next http.Handler) http.Handler {
	index, _ := web.Files.ReadFile("index.html")
	page := strings.Replace(string(index), "</head>", `<link rel="stylesheet" href="/android.css"><script type="module" src="/android.js"></script></head>`, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// MyGo's Android bridge passes header names through verbatim. net/http
		// requires canonical names for Get, including multipart and Origin checks.
		header := make(http.Header, len(r.Header))
		for name, values := range r.Header {
			for _, value := range values {
				header.Add(name, value)
			}
		}
		r.Header = header
		switch r.URL.Path {
		case "/", "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, page)
		case "/android.js", "/android.css":
			http.FileServer(http.FS(mobileFiles)).ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}
