package handler

import (
	"io/fs"
	"net/http"

	"pep-po-tool/web"
)

// UIHandler serves the embedded HTML/JS/CSS frontend.
type UIHandler struct {
	staticFS http.Handler
}

// NewUIHandler constructs a UIHandler backed by web.Assets.
func NewUIHandler() *UIHandler {
	sub, _ := fs.Sub(web.Assets, ".")
	return &UIHandler{
		staticFS: http.FileServer(http.FS(sub)),
	}
}

// Index serves index.html at GET /.
func (h *UIHandler) Index(w http.ResponseWriter, r *http.Request) {
	data, err := web.Assets.ReadFile("index.html")
	if err != nil {
		http.Error(w, "UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// Static serves embedded JS and CSS assets under /static/.
func (h *UIHandler) Static() http.Handler {
	return http.StripPrefix("/static/", h.staticFS)
}
