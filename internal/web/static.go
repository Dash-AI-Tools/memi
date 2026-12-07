package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
)

//go:embed static
var staticFS embed.FS

// loadAssets fingerprints static files so templates can reference them with a
// cache-busting ?v= and the server can mark them immutable.
func (a *App) loadAssets() {
	a.assets = map[string]string{}
	_ = fs.WalkDir(staticFS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := staticFS.ReadFile(p)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(b)
		a.assets[p[len("static/"):]] = hex.EncodeToString(sum[:4])
		return nil
	})
}

// asset returns the URL of a static file with its version.
func (a *App) asset(name string) string {
	if v, ok := a.assets[name]; ok {
		return "/static/" + name + "?v=" + v
	}
	return "/static/" + name
}

func (a *App) staticRoutes() {
	sub, _ := fs.Sub(staticFS, "static")
	files := http.StripPrefix("/static/", http.FileServerFS(sub))
	a.mux.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		files.ServeHTTP(w, r)
	})
	a.mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, a.asset("logo.svg"), http.StatusFound)
	})
}
