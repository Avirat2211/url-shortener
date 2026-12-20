package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-gonic/gin"
)

type fakeStore struct {
	urls       map[string]string
	createErr  error
	resolveErr error
}

func (f *fakeStore) Create(_ context.Context, userID, longURL string) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	f.urls["abc1234"] = longURL
	return "abc1234", nil
}

func (f *fakeStore) Resolve(_ context.Context, code string) (string, error) {
	if f.resolveErr != nil {
		return "", f.resolveErr
	}
	if u, ok := f.urls[code]; ok {
		return u, nil
	}
	return "", store.ErrNotFound
}

func newRouter(fs *fakeStore, ready error) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := New(Options{
		Store:   fs,
		BaseURL: "https://sho.rt/",
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Ready:   map[string]Check{"postgres": func(context.Context) error { return ready }},
	})
	r := gin.New()
	h.Register(r)
	return r
}

func do(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestCreate(t *testing.T) {
	fs := &fakeStore{urls: map[string]string{}}
	w := do(newRouter(fs, nil), "POST", "/create-short-url", `{"long_url":"https://example.com","user_id":"u1"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var resp map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["short_url"] != "https://sho.rt/abc1234" {
		t.Fatalf("short_url = %q", resp["short_url"])
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	r := newRouter(&fakeStore{urls: map[string]string{}}, nil)
	for _, body := range []string{
		`not json`,
		`{"long_url":"https://example.com"}`,
		`{"long_url":"javascript:alert(1)","user_id":"u"}`,
		`{"long_url":"https://sho.rt/abc","user_id":"u"}`,
	} {
		if w := do(r, "POST", "/create-short-url", body); w.Code != http.StatusBadRequest {
			t.Errorf("body %s: status %d, want 400", body, w.Code)
		}
	}
}

func TestCreateHidesInternalErrors(t *testing.T) {
	fs := &fakeStore{urls: map[string]string{}, createErr: errors.New("pq: secret internal detail")}
	w := do(newRouter(fs, nil), "POST", "/create-short-url", `{"long_url":"https://example.com","user_id":"u"}`)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
}

func TestRedirect(t *testing.T) {
	fs := &fakeStore{urls: map[string]string{"abc1234": "https://example.com/x"}}
	r := newRouter(fs, nil)

	w := do(r, "GET", "/abc1234", "")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://example.com/x" {
		t.Fatalf("status %d location %q", w.Code, w.Header().Get("Location"))
	}
	if w := do(r, "GET", "/nope123", ""); w.Code != http.StatusNotFound {
		t.Fatalf("missing code: status %d", w.Code)
	}
	if w := do(r, "GET", "/bad-code", ""); w.Code != http.StatusNotFound {
		t.Fatalf("invalid code: status %d", w.Code)
	}
	fs.resolveErr = errors.New("db down")
	if w := do(r, "GET", "/abc1234", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("store error: status %d", w.Code)
	}
}

func TestHealthRoutesDoNotCollideWithCodes(t *testing.T) {
	if w := do(newRouter(&fakeStore{}, nil), "GET", "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("healthz: %d", w.Code)
	}
	if w := do(newRouter(&fakeStore{}, nil), "GET", "/readyz", ""); w.Code != http.StatusOK {
		t.Fatalf("readyz: %d", w.Code)
	}
	if w := do(newRouter(&fakeStore{}, errors.New("down")), "GET", "/readyz", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz with db down: %d", w.Code)
	}
}
