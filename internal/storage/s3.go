package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// S3Storage implements service.ObjectStorage against Neon Object Storage (S3-compatible, path-style + AWS SigV4).
type S3Storage struct {
	endpointURL string
	host        string
	region      string
	accessKey   string
	secretKey   string
	bucket      string
	client      *http.Client
	nowFn       func() time.Time
}

// NewS3Storage constructs an S3Storage client using path-style addressing for Neon Object Storage.
func NewS3Storage(endpointURL, region, accessKey, secretKey, bucket string) (*S3Storage, error) {
	ep := strings.TrimRight(strings.TrimSpace(endpointURL), "/")
	if ep == "" {
		return &S3Storage{}, nil
	}
	parsed, err := url.Parse(ep)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("invalid AWS_ENDPOINT_URL_S3 %q", endpointURL)
	}
	if strings.TrimSpace(region) == "" {
		region = "us-east-1"
	}

	return &S3Storage{
		endpointURL: ep,
		host:        parsed.Host,
		region:      strings.TrimSpace(region),
		accessKey:   strings.TrimSpace(accessKey),
		secretKey:   strings.TrimSpace(secretKey),
		bucket:      strings.TrimSpace(bucket),
		client: &http.Client{
			Timeout: 20 * time.Second,
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:       5 * time.Second,
					FallbackDelay: 100 * time.Millisecond,
				}).DialContext,
			},
		},
		nowFn: func() time.Time { return time.Now().UTC() },
	}, nil
}

// IsConfigured reports whether S3 object storage credentials and endpoint are present.
func (s *S3Storage) IsConfigured() bool {
	return s != nil && s.endpointURL != "" && s.accessKey != "" && s.secretKey != "" && s.bucket != ""
}

// UploadPDF uploads raw PDF bytes using path-style PUT signed with AWS SigV4.
func (s *S3Storage) UploadPDF(ctx context.Context, objectKey string, data []byte, contentType string) error {
	if !s.IsConfigured() {
		return fmt.Errorf("s3 object storage is not configured")
	}
	if contentType == "" {
		contentType = "application/pdf"
	}

	now := s.nowFn().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	canonicalURI := s.canonicalPath(objectKey)
	payloadHash := sha256Hex(data)

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		s.host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		http.MethodPut,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	sig := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), stringToSign))
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, scope, signedHeaders, sig)

	targetURL := s.endpointURL + canonicalURI
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build s3 put request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("Authorization", authHeader)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 put failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("s3 put returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// CreateSignedURL generates an AWS SigV4 presigned GET URL using path-style addressing.
func (s *S3Storage) CreateSignedURL(_ context.Context, objectKey string, expiresInSeconds int) (string, error) {
	if !s.IsConfigured() {
		return "", fmt.Errorf("s3 object storage is not configured")
	}
	if expiresInSeconds <= 0 {
		expiresInSeconds = 300
	}

	now := s.nowFn().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)

	canonicalURI := s.canonicalPath(objectKey)
	params := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    s.accessKey + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.Itoa(expiresInSeconds),
		"X-Amz-SignedHeaders": "host",
	}

	canonicalQuery := buildCanonicalQuery(params)
	canonicalHeaders := fmt.Sprintf("host:%s\n", s.host)
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	sig := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), stringToSign))
	return fmt.Sprintf("%s%s?%s&X-Amz-Signature=%s", s.endpointURL, canonicalURI, canonicalQuery, sig), nil
}

// DeletePDF deletes objectKey from the private bucket using path-style AWS SigV4 DELETE.
func (s *S3Storage) DeletePDF(ctx context.Context, objectKey string) error {
	if !s.IsConfigured() {
		return nil
	}
	now := s.nowFn().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	canonicalURI := s.canonicalPath(objectKey)
	payloadHash := sha256Hex(nil)

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		s.host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		http.MethodDelete,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	sig := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), stringToSign))
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, scope, signedHeaders, sig)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.endpointURL+canonicalURI, nil)
	if err != nil {
		return fmt.Errorf("build s3 delete request: %w", err)
	}
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("Authorization", authHeader)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 delete failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("s3 delete returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func (s *S3Storage) canonicalPath(objectKey string) string {
	cleanKey := strings.TrimLeft(objectKey, "/")
	segments := []string{awsURIEncode(s.bucket)}
	for _, seg := range strings.Split(cleanKey, "/") {
		if seg != "" {
			segments = append(segments, awsURIEncode(seg))
		}
	}
	return "/" + strings.Join(segments, "/")
}

func (s *S3Storage) signingKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+s.secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, s.region)
	kService := hmacSHA256(kRegion, "s3")
	return hmacSHA256(kService, "aws4_request")
}

func buildCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, awsURIEncode(k)+"="+awsURIEncode(params[k]))
	}
	return strings.Join(pairs, "&")
}

func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}
