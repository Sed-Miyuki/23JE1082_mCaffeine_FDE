package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SupabaseStorage stores and signs PDF objects in a private Supabase Storage bucket.
type SupabaseStorage struct {
	baseURL    string
	serviceKey string
	bucket     string
	client     *http.Client
}

// NewSupabaseStorage constructs a SupabaseStorage client.
func NewSupabaseStorage(baseURL, serviceKey, bucket string) *SupabaseStorage {
	return &SupabaseStorage{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		serviceKey: strings.TrimSpace(serviceKey),
		bucket:     strings.TrimSpace(bucket),
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// IsConfigured reports whether Supabase Storage credentials are present.
func (s *SupabaseStorage) IsConfigured() bool {
	return s != nil && s.baseURL != "" && s.serviceKey != "" && s.bucket != ""
}

// UploadPDF uploads raw PDF bytes to the private bucket under objectKey.
func (s *SupabaseStorage) UploadPDF(ctx context.Context, objectKey string, data []byte, contentType string) error {
	if !s.IsConfigured() {
		return fmt.Errorf("object storage is not configured")
	}
	if contentType == "" {
		contentType = "application/pdf"
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		escapeObjectKey(objectKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build storage upload request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "true")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("storage upload failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("storage upload returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// CreateSignedURL generates a short-lived signed URL for reading objectKey from a private bucket.
func (s *SupabaseStorage) CreateSignedURL(ctx context.Context, objectKey string, expiresInSeconds int) (string, error) {
	if !s.IsConfigured() {
		return "", fmt.Errorf("object storage is not configured")
	}
	if expiresInSeconds <= 0 {
		expiresInSeconds = 300
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/sign/%s/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		escapeObjectKey(objectKey),
	)

	payload, _ := json.Marshal(map[string]int{"expiresIn": expiresInSeconds})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("build signed url request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("create signed url failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("signed url returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		SignedURL string `json:"signedURL"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || strings.TrimSpace(parsed.SignedURL) == "" {
		return "", fmt.Errorf("invalid signed url response from storage")
	}

	signed := strings.TrimSpace(parsed.SignedURL)
	if strings.HasPrefix(signed, "http://") || strings.HasPrefix(signed, "https://") {
		return signed, nil
	}
	if strings.HasPrefix(signed, "/storage/v1/") {
		return s.baseURL + signed, nil
	}
	if !strings.HasPrefix(signed, "/") {
		signed = "/" + signed
	}
	return s.baseURL + "/storage/v1" + signed, nil
}

// DeletePDF deletes objectKey from the Supabase Storage bucket.
func (s *SupabaseStorage) DeletePDF(ctx context.Context, objectKey string) error {
	if !s.IsConfigured() {
		return nil
	}
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		escapeObjectKey(objectKey),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build storage delete request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("storage delete failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("storage delete returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func escapeObjectKey(key string) string {
	parts := strings.Split(strings.TrimLeft(key, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
