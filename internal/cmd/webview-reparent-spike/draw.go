package main

import (
	_ "embed"
	"net"
	"net/http"
	"os"
)

//go:embed draw-host.js
var drawHost []byte

//go:embed draw-editor.js
var drawEditor []byte

// serveDrawFixture serves the already-built MinCode Draw UI from a test-only
// loopback listener. It does not start a plugin process or touch a real file.
func serveDrawFixture() (string, func(), error) {
	directory := os.Getenv("TANGO_REPARENT_DRAW_UI")
	if directory == "" {
		return "", func() {}, nil
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", nil, err
	}
	index, err := root.ReadFile("index.html")
	if err != nil {
		root.Close()
		return "", nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return "", nil, err
	}
	files := http.FileServerFS(root.FS())
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			_, _ = w.Write([]byte(`<script src="/reparent-probe.js"></script>`))
		case "/reparent-probe.js":
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write(drawEditor)
		default:
			files.ServeHTTP(w, r)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String() + "/", func() {
		_ = server.Close()
		_ = root.Close()
	}, nil
}
