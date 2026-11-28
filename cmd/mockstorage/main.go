package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
)

type storedObject struct {
	contentType string
	data        []byte
}

func main() {
	port := os.Getenv("MOCK_STORAGE_PORT")
	if port == "" {
		port = "9090"
	}

	var mu sync.RWMutex
	objects := make(map[string]storedObject)

	mux := http.NewServeMux()
	mux.HandleFunc("/storage/v1/object/sign/", func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/storage/v1/object/sign/")
		switch r.Method {
		case http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"signedURL": "/object/sign/" + key + "?token=local-dev",
			})
		case http.MethodGet:
			mu.RLock()
			obj, ok := objects[key]
			mu.RUnlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", obj.contentType)
			w.Header().Set("Content-Disposition", "inline")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(obj.data)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/storage/v1/object/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/storage/v1/object/")
		data, err := io.ReadAll(io.LimitReader(r.Body, 10*1024*1024))
		if err != nil {
			http.Error(w, "read failed", http.StatusBadRequest)
			return
		}
		ct := r.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/pdf"
		}
		mu.Lock()
		objects[key] = storedObject{contentType: ct, data: data}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"Key": key})
	})

	addr := ":" + port
	fmt.Printf("mock Supabase Storage listening on http://127.0.0.1%s\n", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
