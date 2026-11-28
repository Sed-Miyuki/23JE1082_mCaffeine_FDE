package storage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupabaseStorageUploadAndSign(t *testing.T) {
	var gotAuth, gotUploadPath, gotSignPath string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch {
		case strings.HasPrefix(r.URL.Path, "/storage/v1/object/sign/"):
			gotSignPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"signedURL": "/object/sign/po-pdfs/u1/file.pdf?token=abc",
			})
		case strings.HasPrefix(r.URL.Path, "/storage/v1/object/"):
			gotUploadPath = r.URL.Path
			gotBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"Key":"po-pdfs/u1/file.pdf"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	st := NewSupabaseStorage(srv.URL, "service-secret", "po-pdfs")
	if !st.IsConfigured() {
		t.Fatal("expected storage to be configured")
	}

	pdfBytes := []byte("%PDF-1.4 sample")
	if err := st.UploadPDF(context.Background(), "u1/file.pdf", pdfBytes, "application/pdf"); err != nil {
		t.Fatalf("UploadPDF failed: %v", err)
	}
	if gotAuth != "Bearer service-secret" {
		t.Fatalf("expected bearer header, got %q", gotAuth)
	}
	if gotUploadPath != "/storage/v1/object/po-pdfs/u1/file.pdf" {
		t.Fatalf("unexpected upload path: %q", gotUploadPath)
	}
	if string(gotBody) != string(pdfBytes) {
		t.Fatalf("uploaded body mismatch")
	}

	signedURL, err := st.CreateSignedURL(context.Background(), "u1/file.pdf", 300)
	if err != nil {
		t.Fatalf("CreateSignedURL failed: %v", err)
	}
	if gotSignPath != "/storage/v1/object/sign/po-pdfs/u1/file.pdf" {
		t.Fatalf("unexpected sign path: %q", gotSignPath)
	}
	wantURL := srv.URL + "/storage/v1/object/sign/po-pdfs/u1/file.pdf?token=abc"
	if signedURL != wantURL {
		t.Fatalf("expected %q, got %q", wantURL, signedURL)
	}
}
