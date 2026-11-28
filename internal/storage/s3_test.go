package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestS3StoragePutAndPresign(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotPayloadHash string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotPayloadHash = r.Header.Get("x-amz-content-sha256")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s3, err := NewS3Storage(srv.URL, "ap-southeast-1", "AKIA_TEST", "SECRET_TEST", "uploads")
	if err != nil {
		t.Fatalf("NewS3Storage failed: %v", err)
	}
	s3.nowFn = func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) }

	pdf := []byte("%PDF-1.4 test")
	if err := s3.UploadPDF(context.Background(), "pos/u1/sample.pdf", pdf, "application/pdf"); err != nil {
		t.Fatalf("UploadPDF failed: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/uploads/pos/u1/sample.pdf" {
		t.Fatalf("unexpected method/path: %s %s", gotMethod, gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIA_TEST/20261128/ap-southeast-1/s3/aws4_request") {
		t.Fatalf("unexpected SigV4 auth header: %s", gotAuth)
	}
	if gotPayloadHash == "" || string(gotBody) != string(pdf) {
		t.Fatalf("payload hash or body mismatch")
	}

	signed, err := s3.CreateSignedURL(context.Background(), "pos/u1/sample.pdf", 300)
	if err != nil {
		t.Fatalf("CreateSignedURL failed: %v", err)
	}
	if !strings.HasPrefix(signed, srv.URL+"/uploads/pos/u1/sample.pdf?") || !strings.Contains(signed, "X-Amz-Signature=") {
		t.Fatalf("unexpected presigned url: %s", signed)
	}
}
