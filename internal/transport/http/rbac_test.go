package httptransport_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/service"
	httptransport "pep-po-tool/internal/transport/http"
	"pep-po-tool/internal/transport/http/handler"
)

// --- Thread-safe in-memory repository stub implementing service ports & transaction semantics ---

type memStore struct {
	mu            sync.Mutex
	seq           int
	users         map[string]domain.User
	refreshTokens map[string]domain.RefreshToken
	pos           map[string]domain.PurchaseOrder
	history       map[string][]domain.ActionHistory
}

func newMemStore() *memStore {
	return &memStore{
		users:         make(map[string]domain.User),
		refreshTokens: make(map[string]domain.RefreshToken),
		pos:           make(map[string]domain.PurchaseOrder),
		history:       make(map[string][]domain.ActionHistory),
	}
}

func (s *memStore) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d", prefix, s.seq)
}

func (s *memStore) FindByUsernameOrEmail(_ context.Context, login string) (*domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := strings.ToLower(strings.TrimSpace(login))
	for _, u := range s.users {
		if strings.ToLower(u.Username) == norm || strings.ToLower(u.Email) == norm {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *memStore) FindByID(_ context.Context, id string) (*domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := u
	return &cp, nil
}

func (s *memStore) Upsert(_ context.Context, user domain.User) (*domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if user.ID == "" {
		user.ID = s.nextID("usr")
	}
	user.CreatedAt = time.Now().UTC()
	s.users[user.ID] = user
	cp := user
	return &cp, nil
}

func (s *memStore) clonePO(po domain.PurchaseOrder) domain.PurchaseOrder {
	cp := po
	cp.LineItems = append([]domain.LineItem(nil), po.LineItems...)
	return cp
}

type memRepoAdapter struct {
	store *memStore
}

func (a *memRepoAdapter) Create(_ context.Context, token domain.RefreshToken) (*domain.RefreshToken, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	token.ID = a.store.nextID("rt")
	token.CreatedAt = time.Now().UTC()
	a.store.refreshTokens[token.ID] = token
	cp := token
	return &cp, nil
}

func (a *memRepoAdapter) GetByHashForUpdate(_ context.Context, tokenHash string) (*domain.RefreshToken, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	for _, rt := range a.store.refreshTokens {
		if rt.TokenHash == tokenHash {
			cp := rt
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (a *memRepoAdapter) Revoke(_ context.Context, tokenID string, replacedByID *string) error {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	rt, ok := a.store.refreshTokens[tokenID]
	if !ok {
		return nil
	}
	if rt.RevokedAt == nil {
		now := time.Now().UTC()
		rt.RevokedAt = &now
		rt.ReplacedBy = replacedByID
		a.store.refreshTokens[tokenID] = rt
	}
	return nil
}

func (a *memRepoAdapter) RevokeByHash(_ context.Context, tokenHash string) error {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	now := time.Now().UTC()
	for id, rt := range a.store.refreshTokens {
		if rt.TokenHash == tokenHash && rt.RevokedAt == nil {
			rt.RevokedAt = &now
			a.store.refreshTokens[id] = rt
		}
	}
	return nil
}

func (a *memRepoAdapter) RevokeAllForUser(_ context.Context, userID string) error {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	now := time.Now().UTC()
	for id, rt := range a.store.refreshTokens {
		if rt.UserID == userID && rt.RevokedAt == nil {
			rt.RevokedAt = &now
			a.store.refreshTokens[id] = rt
		}
	}
	return nil
}

func (a *memRepoAdapter) CreatePO(_ context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if po.PONumber != nil {
		norm := strings.ToUpper(strings.TrimSpace(*po.PONumber))
		for _, existing := range a.store.pos {
			if existing.PONumber != nil && strings.ToUpper(strings.TrimSpace(*existing.PONumber)) == norm {
				return nil, domain.ErrDuplicatePO
			}
		}
	}
	po.ID = a.store.nextID("po")
	now := time.Now().UTC()
	po.CreatedAt = now
	po.UpdatedAt = now
	a.store.pos[po.ID] = a.store.clonePO(*po)
	cp := a.store.clonePO(*po)
	return &cp, nil
}

// Satisfy service.PORepository.Create while keeping RefreshTokenRepository.Create distinct via a tiny wrapper.
type poRepoAdapter struct {
	*memRepoAdapter
}

func (p *poRepoAdapter) Create(ctx context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error) {
	return p.CreatePO(ctx, po)
}

func (a *memRepoAdapter) Update(_ context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if _, ok := a.store.pos[po.ID]; !ok {
		return nil, domain.ErrNotFound
	}
	if po.PONumber != nil {
		norm := strings.ToUpper(strings.TrimSpace(*po.PONumber))
		for _, existing := range a.store.pos {
			if existing.ID != po.ID && existing.PONumber != nil && strings.ToUpper(strings.TrimSpace(*existing.PONumber)) == norm {
				return nil, domain.ErrDuplicatePO
			}
		}
	}
	po.UpdatedAt = time.Now().UTC()
	a.store.pos[po.ID] = a.store.clonePO(*po)
	cp := a.store.clonePO(*po)
	return &cp, nil
}

func (a *memRepoAdapter) ReplaceLineItems(_ context.Context, poID string, items []domain.LineItem) error {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	po, ok := a.store.pos[poID]
	if !ok {
		return domain.ErrNotFound
	}
	cpItems := append([]domain.LineItem(nil), items...)
	for i := range cpItems {
		cpItems[i].POID = poID
		cpItems[i].LineOrder = i + 1
	}
	po.LineItems = cpItems
	a.store.pos[poID] = po
	return nil
}

func (a *memRepoAdapter) GetByID(_ context.Context, id string) (*domain.PurchaseOrder, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	po, ok := a.store.pos[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := a.store.clonePO(po)
	return &cp, nil
}

func (a *memRepoAdapter) GetByIDForUpdate(ctx context.Context, id string) (*domain.PurchaseOrder, error) {
	return a.GetByID(ctx, id)
}

func (a *memRepoAdapter) ListVisible(_ context.Context, user domain.AuthUser, scope string) ([]domain.PurchaseOrder, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var out []domain.PurchaseOrder
	for _, po := range a.store.pos {
		switch scope {
		case "my":
			if user.IsCreator && po.CreatedBy == user.ID {
				out = append(out, a.store.clonePO(po))
			}
		case "queue":
			if user.IsApprover && po.Status == domain.StatusSubmitted {
				out = append(out, a.store.clonePO(po))
			}
		default:
			if (user.IsCreator && po.CreatedBy == user.ID) || (user.IsApprover && po.Status != domain.StatusDraft) {
				out = append(out, a.store.clonePO(po))
			}
		}
	}
	if out == nil {
		out = []domain.PurchaseOrder{}
	}
	return out, nil
}

func (a *memRepoAdapter) ExistsPONumber(_ context.Context, poNumber string, excludePOID string) (bool, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	norm := strings.ToUpper(strings.TrimSpace(poNumber))
	for _, po := range a.store.pos {
		if po.ID == excludePOID || po.PONumber == nil {
			continue
		}
		if strings.ToUpper(strings.TrimSpace(*po.PONumber)) == norm {
			return true, nil
		}
	}
	return false, nil
}

func (a *memRepoAdapter) UpdatePDF(_ context.Context, poID, storageKey, filename string) error {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	po, ok := a.store.pos[poID]
	if !ok {
		return domain.ErrNotFound
	}
	po.PDFStorageKey = storageKey
	po.PDFFilename = filename
	po.UpdatedAt = time.Now().UTC()
	a.store.pos[poID] = po
	return nil
}

func (a *memRepoAdapter) DeleteDraft(_ context.Context, poID, creatorID string) (bool, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	po, ok := a.store.pos[poID]
	if !ok || po.CreatedBy != creatorID || po.Status != domain.StatusDraft {
		return false, nil
	}
	delete(a.store.pos, poID)
	delete(a.store.history, poID)
	return true, nil
}

func (a *memRepoAdapter) ResetAllData(_ context.Context) ([]string, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var keys []string
	for _, po := range a.store.pos {
		if po.PDFStorageKey != "" && po.PDFStorageKey != "manual-entry" {
			keys = append(keys, po.PDFStorageKey)
		}
	}
	a.store.pos = make(map[string]domain.PurchaseOrder)
	a.store.history = make(map[string][]domain.ActionHistory)
	return keys, nil
}

func (a *memRepoAdapter) TransitionToSubmitted(_ context.Context, poID, creatorID string, totalsMatch bool, calculatedTotalPaise *int64, warning string) (bool, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	po, ok := a.store.pos[poID]
	if !ok || po.CreatedBy != creatorID || (po.Status != domain.StatusDraft && po.Status != domain.StatusRejected) {
		return false, nil
	}
	po.Status = domain.StatusSubmitted
	po.TotalsMatch = totalsMatch
	po.CalculatedTotalPaise = calculatedTotalPaise
	po.ExtractionWarning = warning
	po.UpdatedAt = time.Now().UTC()
	a.store.pos[poID] = po
	return true, nil
}

func (a *memRepoAdapter) TransitionDecision(_ context.Context, poID, approverID string, targetStatus domain.POStatus) (bool, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	po, ok := a.store.pos[poID]
	if !ok || po.Status != domain.StatusSubmitted || po.CreatedBy == approverID {
		return false, nil
	}
	po.Status = targetStatus
	po.UpdatedAt = time.Now().UTC()
	a.store.pos[poID] = po
	return true, nil
}

func (a *memRepoAdapter) Append(_ context.Context, entry domain.ActionHistory) (*domain.ActionHistory, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	entry.ID = a.store.nextID("hist")
	entry.CreatedAt = time.Now().UTC()
	a.store.history[entry.POID] = append(a.store.history[entry.POID], entry)
	cp := entry
	return &cp, nil
}

func (a *memRepoAdapter) ListByPOID(_ context.Context, poID string) ([]domain.ActionHistory, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	h := append([]domain.ActionHistory(nil), a.store.history[poID]...)
	if h == nil {
		h = []domain.ActionHistory{}
	}
	return h, nil
}

// Ensure memTxRunner passes poRepoAdapter as PORepository
type fullMemTxRunner struct {
	store *memStore
}

func (r *fullMemTxRunner) RunInTx(ctx context.Context, fn func(ctx context.Context, repos service.TxRepos) error) error {
	r.store.mu.Lock()
	poSnap := make(map[string]domain.PurchaseOrder, len(r.store.pos))
	for k, v := range r.store.pos {
		poSnap[k] = r.store.clonePO(v)
	}
	histSnap := make(map[string][]domain.ActionHistory, len(r.store.history))
	for k, v := range r.store.history {
		histSnap[k] = append([]domain.ActionHistory(nil), v...)
	}
	rtSnap := make(map[string]domain.RefreshToken, len(r.store.refreshTokens))
	for k, v := range r.store.refreshTokens {
		rtSnap[k] = v
	}
	r.store.mu.Unlock()

	base := &memRepoAdapter{store: r.store}
	err := fn(ctx, service.TxRepos{
		Users:         r.store,
		RefreshTokens: base,
		POs:           &poRepoAdapter{base},
		History:       base,
	})
	if err != nil {
		r.store.mu.Lock()
		r.store.pos = poSnap
		r.store.history = histSnap
		r.store.refreshTokens = rtSnap
		r.store.mu.Unlock()
		return err
	}
	return nil
}

// --- Test Harness ---

type memStorage struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newMemStorage() *memStorage {
	return &memStorage{objects: make(map[string][]byte)}
}

func (m *memStorage) IsConfigured() bool { return true }

func (m *memStorage) UploadPDF(_ context.Context, objectKey string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := append([]byte(nil), data...)
	m.objects[objectKey] = cp
	return nil
}

func (m *memStorage) CreateSignedURL(_ context.Context, objectKey string, _ int) (string, error) {
	return "https://storage.example.test/signed/" + objectKey + "?token=xyz", nil
}

func (m *memStorage) DeletePDF(_ context.Context, objectKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, objectKey)
	return nil
}

func setupTestServer(t *testing.T) (http.Handler, *memStore) {
	return setupTestServerWithReset(t, false)
}

func setupTestServerWithReset(t *testing.T, allowReset bool) (http.Handler, *memStore) {
	t.Helper()
	store := newMemStore()
	base := &memRepoAdapter{store: store}
	poRepo := &poRepoAdapter{base}
	tx := &fullMemTxRunner{store: store}
	st := newMemStorage()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	authSvc, err := service.NewAuthService(store, base, tx, "test-secret-key-32-bytes-minimum")
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	poSvc := service.NewPOService(poRepo, base, tx, st, logger)

	seed := func(username string, isCreator, isApprover bool) {
		hash, err := service.HashPassword("Pass@123")
		if err != nil {
			t.Fatalf("HashPassword: %v", err)
		}
		_, _ = store.Upsert(context.Background(), domain.User{
			Username:     username,
			Email:        username + "@pepbrands.local",
			PasswordHash: hash,
			IsCreator:    isCreator,
			IsApprover:   isApprover,
		})
	}
	seed("creator1", true, false)
	seed("creator2", true, false)
	seed("approver1", false, true)
	seed("lead1", true, true)

	router := httptransport.NewRouter(
		logger,
		authSvc,
		handler.NewHealthHandler(nil, logger),
		handler.NewAuthHandler(authSvc, false, allowReset, logger),
		handler.NewPOHandler(poSvc, allowReset, logger),
		handler.NewUIHandler(),
	)
	return router, store
}

type authSession struct {
	accessCookie  *http.Cookie
	refreshCookie *http.Cookie
	pair          service.TokenPair
}

func loginUser(t *testing.T, h http.Handler, username, password string) authSession {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"login": username, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: status=%d body=%s", username, rec.Code, rec.Body.String())
	}

	var sess authSession
	_ = json.Unmarshal(rec.Body.Bytes(), &sess.pair)
	for _, c := range rec.Result().Cookies() {
		switch c.Name {
		case "pep_access":
			sess.accessCookie = c
		case "pep_refresh":
			sess.refreshCookie = c
		}
	}
	if sess.accessCookie == nil || sess.refreshCookie == nil {
		t.Fatalf("expected both pep_access and pep_refresh cookies for %s", username)
	}
	return sess
}

func doReq(h http.Handler, method, path string, cookie *http.Cookie, payload any) *httptest.ResponseRecorder {
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestJWTAccessAndRefreshTokenLifecycle(t *testing.T) {
	h, _ := setupTestServer(t)

	sess := loginUser(t, h, "creator1", "Pass@123")

	// 1. Access token is a valid 3-part HS256 JWT and works via Bearer header too
	parts := strings.Split(sess.pair.AccessToken, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3-part JWT, got %d parts", len(parts))
	}
	reqBearer := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+sess.pair.AccessToken)
	recBearer := httptest.NewRecorder()
	h.ServeHTTP(recBearer, reqBearer)
	if recBearer.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid Bearer JWT, got %d", recBearer.Code)
	}

	// 2. Reject alg:none JWT attack
	algNoneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	forged := algNoneHdr + "." + parts[1] + "."
	reqForged := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	reqForged.Header.Set("Authorization", "Bearer "+forged)
	recForged := httptest.NewRecorder()
	h.ServeHTTP(recForged, reqForged)
	if recForged.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for alg:none JWT, got %d", recForged.Code)
	}

	// 3. Refresh token rotation issues new token pair and revokes old refresh token
	recRefresh := doReq(h, http.MethodPost, "/api/auth/refresh", sess.refreshCookie, nil)
	if recRefresh.Code != http.StatusOK {
		t.Fatalf("expected 200 on first refresh, got %d: %s", recRefresh.Code, recRefresh.Body.String())
	}
	var rotatedPair service.TokenPair
	_ = json.Unmarshal(recRefresh.Body.Bytes(), &rotatedPair)
	if rotatedPair.RefreshToken == "" || rotatedPair.RefreshToken == sess.pair.RefreshToken {
		t.Fatalf("expected a new rotated refresh token")
	}

	// 4. Replay of old refresh token triggers reuse detection -> 401 AND revokes rotated token too!
	recReplay := doReq(h, http.MethodPost, "/api/auth/refresh", sess.refreshCookie, nil)
	if recReplay.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on replayed refresh token, got %d", recReplay.Code)
	}
	recAfterLockdown := doReq(h, http.MethodPost, "/api/auth/refresh", nil, map[string]string{
		"refresh_token": rotatedPair.RefreshToken,
	})
	if recAfterLockdown.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after reuse detection revoked user's sessions, got %d", recAfterLockdown.Code)
	}

	// 5. Explicit logout revokes refresh token in DB
	sess2 := loginUser(t, h, "creator1", "Pass@123")
	recLogout := doReq(h, http.MethodPost, "/api/auth/logout", sess2.refreshCookie, nil)
	if recLogout.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", recLogout.Code)
	}
	recAfterLogout := doReq(h, http.MethodPost, "/api/auth/refresh", sess2.refreshCookie, nil)
	if recAfterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 refreshing after logout, got %d", recAfterLogout.Code)
	}
}

func TestRBACAndWorkflowRules(t *testing.T) {
	h, _ := setupTestServer(t)

	// Rule 1: Unauthenticated requests refused with 401
	if rec := doReq(h, http.MethodGet, "/api/pos", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated GET /api/pos, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodGet, "/api/auth/me", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated GET /api/auth/me, got %d", rec.Code)
	}

	c1 := loginUser(t, h, "creator1", "Pass@123").accessCookie
	c2 := loginUser(t, h, "creator2", "Pass@123").accessCookie
	a1 := loginUser(t, h, "approver1", "Pass@123").accessCookie
	l1 := loginUser(t, h, "lead1", "Pass@123").accessCookie

	// Approver-only cannot create a PO (403)
	validPO := map[string]any{
		"po_number":            "PO-2026-001",
		"po_date":              "2026-11-15",
		"vendor_name":          "ABC Industries",
		"document_total_paise": 6000000,
		"line_items": []map[string]any{
			{"sku": "MC-001", "description": "Body Wash", "quantity": 500, "unit_price_paise": 12000, "line_total_paise": 6000000},
		},
	}
	if rec := doReq(h, http.MethodPost, "/api/pos", a1, validPO); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for approver1 creating PO, got %d", rec.Code)
	}

	// Creator1 creates a DRAFT PO
	createRec := doReq(h, http.MethodPost, "/api/pos", c1, validPO)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating PO, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	poID := createResp.PurchaseOrder.ID

	// Rule 4: Creator2 cannot see, open, edit, or submit Creator1's PO (404)
	if rec := doReq(h, http.MethodGet, "/api/pos/"+poID, c2, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for creator2 opening creator1 PO, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPut, "/api/pos/"+poID, c2, validPO); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for creator2 editing creator1 PO, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/submit", c2, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for creator2 submitting creator1 PO, got %d", rec.Code)
	}

	// Duplicate PO number across creators rejected without revealing creator1's PO
	dupRec := doReq(h, http.MethodPost, "/api/pos", c2, validPO)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate PO number, got %d", dupRec.Code)
	}
	if strings.Contains(dupRec.Body.String(), "creator1") || strings.Contains(dupRec.Body.String(), "ABC Industries") {
		t.Fatalf("duplicate PO response leaked existing PO info: %s", dupRec.Body.String())
	}

	// Rule 5: Approver1 cannot approve a DRAFT PO (409)
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/approve", a1, map[string]string{}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 approving DRAFT PO, got %d", rec.Code)
	}

	// Creator1 submits PO -> SUBMITTED
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/submit", c1, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 submitting PO, got %d: %s", rec.Code, rec.Body.String())
	}

	// Rule 2: Creator1 cannot approve or reject (403)
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/approve", c1, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for creator1 approving, got %d", rec.Code)
	}

	// Rule 4: Creator1 cannot edit SUBMITTED PO (409)
	if rec := doReq(h, http.MethodPut, "/api/pos/"+poID, c1, validPO); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 editing SUBMITTED PO, got %d", rec.Code)
	}

	// Rule 6: Reject with empty reason fails (400)
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/reject", a1, map[string]string{"reason": "   "}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting with blank reason, got %d", rec.Code)
	}

	// Approver1 rejects with valid reason -> REJECTED
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/reject", a1, map[string]string{"reason": "Unit rate mismatch"}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 rejecting PO, got %d: %s", rec.Code, rec.Body.String())
	}

	// Creator1 edits REJECTED PO and resubmits -> SUBMITTED
	if rec := doReq(h, http.MethodPut, "/api/pos/"+poID, c1, validPO); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 editing REJECTED PO, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/submit", c1, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 resubmitting PO, got %d", rec.Code)
	}

	// Approver1 approves -> APPROVED
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/approve", a1, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 approving PO, got %d: %s", rec.Code, rec.Body.String())
	}

	// Rule 5: Second approve fails with 409; editing APPROVED fails with 409
	if rec := doReq(h, http.MethodPost, "/api/pos/"+poID+"/approve", a1, nil); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on second approve, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPut, "/api/pos/"+poID, c1, validPO); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 editing APPROVED PO, got %d", rec.Code)
	}

	// Verify append-only action history recorded all 5 transitions
	getRec := doReq(h, http.MethodGet, "/api/pos/"+poID, c1, nil)
	var getResp struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(getRec.Body.Bytes(), &getResp)
	if len(getResp.PurchaseOrder.ActionHistory) != 5 {
		t.Fatalf("expected 5 action history entries (CREATED, SUBMITTED, REJECTED, RESUBMITTED, APPROVED), got %d", len(getResp.PurchaseOrder.ActionHistory))
	}

	// Rule 3: lead1 (Creator + Approver) creates and submits own PO -> cannot approve or reject own PO (403)
	leadPO := map[string]any{
		"po_number":            "PO-2026-002",
		"po_date":              "2026-11-16",
		"vendor_name":          "Lead Vendor",
		"document_total_paise": 10000,
		"line_items": []map[string]any{
			{"sku": "SK-1", "description": "Item", "quantity": 1, "unit_price_paise": 10000, "line_total_paise": 10000},
		},
	}
	lCreate := doReq(h, http.MethodPost, "/api/pos", l1, leadPO)
	if lCreate.Code != http.StatusCreated {
		t.Fatalf("lead1 create failed: %d", lCreate.Code)
	}
	var lResp struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(lCreate.Body.Bytes(), &lResp)
	leadPOID := lResp.PurchaseOrder.ID

	if rec := doReq(h, http.MethodPost, "/api/pos/"+leadPOID+"/submit", l1, nil); rec.Code != http.StatusOK {
		t.Fatalf("lead1 submit failed: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/pos/"+leadPOID+"/approve", l1, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when lead1 tries to self-approve, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/pos/"+leadPOID+"/reject", l1, map[string]string{"reason": "nope"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when lead1 tries to self-reject, got %d", rec.Code)
	}

	// Concurrent double-approve by approver1: exactly 1 succeeds (200), 1 fails (409)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doReq(h, http.MethodPost, "/api/pos/"+leadPOID+"/approve", a1, nil)
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)

	okCount, conflictCount := 0, 0
	for c := range codes {
		if c == http.StatusOK {
			okCount++
		} else if c == http.StatusConflict {
			conflictCount++
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("expected 1x 200 and 1x 409 on concurrent approve, got ok=%d conflict=%d", okCount, conflictCount)
	}
}

func doMultipartUpload(h http.Handler, path string, cookie *http.Cookie, filename string, content []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", filename)
	_, _ = part.Write(content)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPDFStorageAttachmentAndEmbeddedUI(t *testing.T) {
	h, _ := setupTestServer(t)

	// 1. Embedded UI HTML & JS served cleanly
	recUI := doReq(h, http.MethodGet, "/", nil, nil)
	if recUI.Code != http.StatusOK || !strings.Contains(recUI.Body.String(), "PEP Brands") {
		t.Fatalf("expected 200 HTML for /, got %d", recUI.Code)
	}
	recJS := doReq(h, http.MethodGet, "/static/app.js", nil, nil)
	if recJS.Code != http.StatusOK || !strings.Contains(recJS.Body.String(), "apiFetch") {
		t.Fatalf("expected 200 JS for /static/app.js, got %d", recJS.Code)
	}

	c1 := loginUser(t, h, "creator1", "Pass@123").accessCookie
	c2 := loginUser(t, h, "creator2", "Pass@123").accessCookie

	createRec := doReq(h, http.MethodPost, "/api/pos", c1, map[string]any{
		"po_number":            "PO-2026-099",
		"po_date":              "2026-11-18",
		"vendor_name":          "ABC Industries",
		"document_total_paise": 50000,
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d", createRec.Code)
	}
	var cResp struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &cResp)
	poID := cResp.PurchaseOrder.ID

	// 2. Non-PDF rejected with 400
	if rec := doMultipartUpload(h, "/api/pos/"+poID+"/pdf", c1, "evil.exe", []byte("not-a-pdf")); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-PDF upload, got %d", rec.Code)
	}

	// 3. > 5 MB rejected with 413
	oversized := append([]byte("%PDF-1.4\n"), make([]byte, service.MaxPDFSizeBytes+10)...)
	if rec := doMultipartUpload(h, "/api/pos/"+poID+"/pdf", c1, "big.pdf", oversized); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >5MB PDF, got %d", rec.Code)
	}

	// 4. Cross-creator PDF attach rejected with 404
	validPDF := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF")
	if rec := doMultipartUpload(h, "/api/pos/"+poID+"/pdf", c2, "po.pdf", validPDF); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for creator2 attaching PDF to creator1 PO, got %d", rec.Code)
	}

	// 5. Valid PDF attach succeeds and GET returns signed URL
	attachRec := doMultipartUpload(h, "/api/pos/"+poID+"/pdf", c1, "sample.pdf", validPDF)
	if attachRec.Code != http.StatusOK {
		t.Fatalf("expected 200 attaching PDF, got %d: %s", attachRec.Code, attachRec.Body.String())
	}
	var aResp struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(attachRec.Body.Bytes(), &aResp)
	if !strings.HasPrefix(aResp.PurchaseOrder.PDFSignedURL, "https://storage.example.test/signed/") {
		t.Fatalf("expected signed URL, got %q", aResp.PurchaseOrder.PDFSignedURL)
	}
}

func TestUploadSamplePDFsWorkflow(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	sample1Path := filepath.Join(root, "sample_1_digital.pdf")
	if _, err := os.Stat(sample1Path); os.IsNotExist(err) {
		t.Skip("sample PDFs not present")
	}

	h, _ := setupTestServer(t)
	c1 := loginUser(t, h, "creator1", "Pass@123").accessCookie
	c2 := loginUser(t, h, "creator2", "Pass@123").accessCookie
	a1 := loginUser(t, h, "approver1", "Pass@123").accessCookie

	readSample := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return b
	}

	// Approver cannot upload PDF (403)
	if rec := doMultipartUpload(h, "/api/pos/upload", a1, "sample_1_digital.pdf", readSample("sample_1_digital.pdf")); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for approver uploading PDF, got %d", rec.Code)
	}

	// 1. Upload sample_1_digital.pdf -> DRAFT with 5 items, totals_match=true, signed URL
	up1 := doMultipartUpload(h, "/api/pos/upload", c1, "sample_1_digital.pdf", readSample("sample_1_digital.pdf"))
	if up1.Code != http.StatusCreated {
		t.Fatalf("upload sample_1 failed: %d %s", up1.Code, up1.Body.String())
	}
	var resp1 struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(up1.Body.Bytes(), &resp1)
	if resp1.PurchaseOrder.PONumber == nil || *resp1.PurchaseOrder.PONumber != "PO-2026-001" {
		t.Fatalf("unexpected PO number: %v", resp1.PurchaseOrder.PONumber)
	}
	if !resp1.PurchaseOrder.TotalsMatch || len(resp1.PurchaseOrder.LineItems) != 5 {
		t.Fatalf("expected totals_match=true and 5 line items, got match=%v count=%d", resp1.PurchaseOrder.TotalsMatch, len(resp1.PurchaseOrder.LineItems))
	}
	if resp1.PurchaseOrder.PDFSignedURL == "" {
		t.Fatalf("expected signed URL on uploaded PO")
	}

	// 2. Upload sample_2_mismatch.pdf -> DRAFT flagged with PO math mismatch; submit blocked (422)
	up2 := doMultipartUpload(h, "/api/pos/upload", c1, "sample_2_mismatch.pdf", readSample("sample_2_mismatch.pdf"))
	if up2.Code != http.StatusCreated {
		t.Fatalf("upload sample_2 failed: %d %s", up2.Code, up2.Body.String())
	}
	var resp2 struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(up2.Body.Bytes(), &resp2)
	if resp2.PurchaseOrder.TotalsMatch || len(resp2.PurchaseOrder.ValidationErrors) == 0 {
		t.Fatalf("expected sample_2 totals_match=false and validation errors")
	}
	if rec := doReq(h, http.MethodPost, "/api/pos/"+resp2.PurchaseOrder.ID+"/submit", c1, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 submitting mismatched PO, got %d", rec.Code)
	}

	// 3. Upload sample_3_resent.pdf by creator2 -> 409 duplicate without leaking creator1 info
	up3 := doMultipartUpload(h, "/api/pos/upload", c2, "sample_3_resent.pdf", readSample("sample_3_resent.pdf"))
	if up3.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate on sample_3, got %d: %s", up3.Code, up3.Body.String())
	}
	if strings.Contains(up3.Body.String(), "creator1") || strings.Contains(up3.Body.String(), "ABC Industries") {
		t.Fatalf("duplicate upload leaked owner/PO details: %s", up3.Body.String())
	}

	// 4. Upload sample_4_garbled.pdf -> DRAFT with extraction_method=manual, empty fields (no garbage), signed URL intact
	up4 := doMultipartUpload(h, "/api/pos/upload", c2, "sample_4_garbled.pdf", readSample("sample_4_garbled.pdf"))
	if up4.Code != http.StatusCreated {
		t.Fatalf("upload sample_4 failed: %d %s", up4.Code, up4.Body.String())
	}
	var resp4 struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(up4.Body.Bytes(), &resp4)
	if resp4.PurchaseOrder.ExtractionMethod != domain.ExtractionManual {
		t.Fatalf("expected extraction_method=manual for sample_4, got %s", resp4.PurchaseOrder.ExtractionMethod)
	}
	if resp4.PurchaseOrder.PONumber != nil || resp4.PurchaseOrder.VendorName != nil {
		t.Fatalf("expected empty fields (no garbage) for sample_4, got po=%v vendor=%v", resp4.PurchaseOrder.PONumber, resp4.PurchaseOrder.VendorName)
	}
	if resp4.PurchaseOrder.ExtractionWarning == "" || resp4.PurchaseOrder.PDFSignedURL == "" {
		t.Fatalf("expected clear warning and signed PDF URL for manual entry on sample_4")
	}
}

func TestDeleteDraftPO(t *testing.T) {
	h, _ := setupTestServer(t)
	c1 := loginUser(t, h, "creator1", "Pass@123").accessCookie
	c2 := loginUser(t, h, "creator2", "Pass@123").accessCookie
	a1 := loginUser(t, h, "approver1", "Pass@123").accessCookie

	rec := doReq(h, http.MethodPost, "/api/pos", c1, map[string]any{
		"po_number":            "PO-DEL-001",
		"po_date":              "2026-11-20",
		"vendor_name":          "Test Vendor",
		"document_total_paise": 10000,
		"line_items": []map[string]any{
			{"sku": "S1", "description": "Item", "quantity": 1, "unit_price_paise": 10000, "line_total_paise": 10000},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d", rec.Code)
	}
	var resp struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	poID := resp.PurchaseOrder.ID

	// Approver cannot delete (403); creator2 cannot delete (404)
	if r := doReq(h, http.MethodDelete, "/api/pos/"+poID, a1, nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for approver delete, got %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/pos/"+poID, c2, nil); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-creator delete, got %d", r.Code)
	}

	// Creator1 deletes DRAFT -> 200 and GET -> 404
	if r := doReq(h, http.MethodDelete, "/api/pos/"+poID, c1, nil); r.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting draft, got %d: %s", r.Code, r.Body.String())
	}
	if r := doReq(h, http.MethodGet, "/api/pos/"+poID, c1, nil); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after draft delete, got %d", r.Code)
	}

	// SUBMITTED PO cannot be deleted (409)
	rec2 := doReq(h, http.MethodPost, "/api/pos", c1, map[string]any{
		"po_number":            "PO-DEL-002",
		"po_date":              "2026-11-20",
		"vendor_name":          "Test Vendor",
		"document_total_paise": 10000,
		"line_items": []map[string]any{
			{"sku": "S1", "description": "Item", "quantity": 1, "unit_price_paise": 10000, "line_total_paise": 10000},
		},
	})
	var resp2 struct {
		PurchaseOrder domain.PurchaseOrder `json:"purchase_order"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	_ = doReq(h, http.MethodPost, "/api/pos/"+resp2.PurchaseOrder.ID+"/submit", c1, nil)
	if r := doReq(h, http.MethodDelete, "/api/pos/"+resp2.PurchaseOrder.ID, c1, nil); r.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting SUBMITTED PO, got %d", r.Code)
	}
}

func TestAdminResetGating(t *testing.T) {
	// 1. Disabled by default (production safe): even approver1 gets 403
	hDisabled, _ := setupTestServerWithReset(t, false)
	a1Disabled := loginUser(t, hDisabled, "approver1", "Pass@123").accessCookie
	if rec := doReq(hDisabled, http.MethodPost, "/api/admin/reset", a1Disabled, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when ALLOW_DEMO_RESET=false, got %d", rec.Code)
	}

	// 2. Enabled (ALLOW_DEMO_RESET=true): creator1 gets 403, approver1 resets all POs -> 200
	hEnabled, _ := setupTestServerWithReset(t, true)
	c1 := loginUser(t, hEnabled, "creator1", "Pass@123").accessCookie
	a1 := loginUser(t, hEnabled, "approver1", "Pass@123").accessCookie

	_ = doReq(hEnabled, http.MethodPost, "/api/pos", c1, map[string]any{
		"po_number":            "PO-RST-001",
		"po_date":              "2026-11-20",
		"vendor_name":          "Test Vendor",
		"document_total_paise": 10000,
	})

	if rec := doReq(hEnabled, http.MethodPost, "/api/admin/reset", c1, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for creator1 calling admin reset, got %d", rec.Code)
	}
	if rec := doReq(hEnabled, http.MethodPost, "/api/admin/reset", a1, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for approver1 calling admin reset, got %d: %s", rec.Code, rec.Body.String())
	}

	listRec := doReq(hEnabled, http.MethodGet, "/api/pos", c1, nil)
	var listResp struct {
		PurchaseOrders []domain.PurchaseOrder `json:"purchase_orders"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if len(listResp.PurchaseOrders) != 0 {
		t.Fatalf("expected 0 POs after reset, got %d", len(listResp.PurchaseOrders))
	}
}
