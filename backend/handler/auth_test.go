package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-gonic/gin"
)

type fakeAccounts struct {
	users    map[string]store.User
	sessions map[string]string // token hash -> email
}

func newFakeAccounts() *fakeAccounts {
	return &fakeAccounts{users: map[string]store.User{}, sessions: map[string]string{}}
}

func (f *fakeAccounts) CreateUser(_ context.Context, email, hash string) (store.User, error) {
	if _, ok := f.users[email]; ok {
		return store.User{}, store.ErrEmailTaken
	}
	u := store.User{ID: int64(len(f.users) + 1), Email: email, PasswordHash: hash}
	f.users[email] = u
	return u, nil
}

func (f *fakeAccounts) UserByEmail(_ context.Context, email string) (store.User, error) {
	u, ok := f.users[email]
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return u, nil
}

func (f *fakeAccounts) CreateSession(_ context.Context, userID int64, hash []byte, _ time.Time) error {
	for _, u := range f.users {
		if u.ID == userID {
			f.sessions[string(hash)] = u.Email
		}
	}
	return nil
}

func (f *fakeAccounts) SessionUser(ctx context.Context, hash []byte) (store.User, error) {
	return f.UserByEmail(ctx, f.sessions[string(hash)])
}

func (f *fakeAccounts) DeleteSession(_ context.Context, hash []byte) error {
	delete(f.sessions, string(hash))
	return nil
}

// client is a browser: it keeps the session cookie between requests.
type client struct {
	t      *testing.T
	r      http.Handler
	cookie *http.Cookie
}

func (c *client) do(method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.r.ServeHTTP(w, req)
	for _, ck := range w.Result().Cookies() {
		if c.cookie = ck; ck.MaxAge < 0 {
			c.cookie = nil
		}
	}
	return w
}

func (c *client) want(status int, method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()
	w := c.do(method, path, body)
	if w.Code != status {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	return w
}

func authRouter(fs *fakeStore, fa *fakeAccounts, authLimit, createLimit int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(Options{
		Store: fs, Accounts: fa, BaseURL: "https://sho.rt", SessionTTL: time.Hour,
		AuthRateLimit: authLimit, CreateRateLimit: createLimit,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}).Register(r)
	return r
}

const alice = `{"email":" Alice@Example.com ","password":"password123"}`

func TestSignupLoginLogout(t *testing.T) {
	fa := newFakeAccounts()
	r := authRouter(&fakeStore{}, fa, 0, 0)
	c := &client{t: t, r: r}

	c.want(http.StatusCreated, "POST", "/api/signup", alice)
	if ck := c.cookie; ck == nil || !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteLaxMode || ck.MaxAge != 3600 {
		t.Fatalf("session cookie = %+v", ck)
	}
	if _, ok := fa.sessions[c.cookie.Value]; ok {
		t.Fatal("session token stored unhashed")
	}
	if strings.Contains(fa.users["alice@example.com"].PasswordHash, "password123") {
		t.Fatal("password stored unhashed")
	}
	if w := c.want(http.StatusOK, "GET", "/api/me", ""); !strings.Contains(w.Body.String(), `"alice@example.com"`) {
		t.Fatalf("me = %s", w.Body)
	}

	// A copy of the cookie must stop working too, not just this browser's.
	stolen := &client{t: t, r: r, cookie: c.cookie}
	c.want(http.StatusNoContent, "POST", "/api/logout", "")
	stolen.want(http.StatusUnauthorized, "GET", "/api/links", "")
	if w := c.want(http.StatusOK, "GET", "/api/me", ""); w.Body.String() != `{"user":null}` {
		t.Fatalf("me after logout = %s", w.Body)
	}

	c.want(http.StatusOK, "POST", "/api/login", alice)
	c.want(http.StatusOK, "POST", "/api/login", alice)
	if len(fa.sessions) != 1 {
		t.Fatalf("%d sessions after signing in again from the same browser, want 1", len(fa.sessions))
	}
}

func TestSignupRejectsBadInput(t *testing.T) {
	c := &client{t: t, r: authRouter(&fakeStore{}, newFakeAccounts(), 0, 0)}
	for _, body := range []string{
		`nope`,
		`{"email":"","password":"password123"}`,
		`{"email":"not-an-email","password":"password123"}`,
		`{"email":"Al <a@b.co>","password":"password123"}`,
		`{"email":"a@b.co","password":"short"}`,
		`{"email":"a@b.co","password":"` + strings.Repeat("x", 129) + `"}`,
	} {
		c.want(http.StatusBadRequest, "POST", "/api/signup", body)
	}
	c.want(http.StatusCreated, "POST", "/api/signup", alice)
	c.want(http.StatusConflict, "POST", "/api/signup", `{"email":"ALICE@example.com","password":"password123"}`)
}

func TestLoginFailuresLookTheSame(t *testing.T) {
	r := authRouter(&fakeStore{}, newFakeAccounts(), 0, 0)
	(&client{t: t, r: r}).want(http.StatusCreated, "POST", "/api/signup", alice)
	c := &client{t: t, r: r}
	wrong := c.want(http.StatusUnauthorized, "POST", "/api/login", `{"email":"alice@example.com","password":"wrong-password"}`)
	missing := c.want(http.StatusUnauthorized, "POST", "/api/login", `{"email":"nobody@example.com","password":"wrong-password"}`)
	if wrong.Body.String() != missing.Body.String() {
		t.Fatalf("responses reveal whether the account exists: %s vs %s", wrong.Body, missing.Body)
	}
	if c.cookie != nil {
		t.Fatal("failed login set a cookie")
	}
}

func TestCreateOwner(t *testing.T) {
	fs := &fakeStore{urls: map[string]string{}}
	fa := newFakeAccounts()
	c := &client{t: t, r: authRouter(fs, fa, 0, 0)}
	const body = `{"long_url":"https://example.com","user_id":"anon"}`

	c.want(http.StatusOK, "POST", "/create-short-url", body)
	if fs.lastOwner != (store.Owner{AnonID: "anon"}) {
		t.Fatalf("signed out: owner = %+v", fs.lastOwner)
	}
	c.want(http.StatusCreated, "POST", "/api/signup", alice)
	c.want(http.StatusOK, "POST", "/create-short-url", body)
	if fs.lastOwner != (store.Owner{AccountID: 1}) {
		t.Fatalf("signed in: owner = %+v", fs.lastOwner)
	}

	// An expired session must not silently produce an anonymous link, but the
	// next attempt works because the dead cookie has been cleared.
	clear(fa.sessions)
	c.want(http.StatusUnauthorized, "POST", "/create-short-url", body)
	c.want(http.StatusOK, "POST", "/create-short-url", body)
}

func TestLinks(t *testing.T) {
	fs := &fakeStore{links: map[int64][]store.Link{2: {{Code: "bobs000"}}}}
	for i := range linksPerPage + 1 {
		fs.links[1] = append(fs.links[1], store.Link{Code: fmt.Sprintf("a%06d", i), LongURL: "https://example.com"})
	}
	c := &client{t: t, r: authRouter(fs, newFakeAccounts(), 0, 0)}
	c.want(http.StatusUnauthorized, "GET", "/api/links", "")
	c.want(http.StatusUnauthorized, "DELETE", "/api/links/a000000", "")
	c.want(http.StatusCreated, "POST", "/api/signup", alice)

	var page struct {
		Links []linkJSON
		Next  *string
	}
	get := func(path string) {
		t.Helper()
		page.Next = nil
		if err := json.Unmarshal(c.want(http.StatusOK, "GET", path, "").Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
	}
	get("/api/links")
	if len(page.Links) != linksPerPage || page.Next == nil || page.Links[0].ShortURL != "https://sho.rt/a000000" {
		t.Fatalf("first page: %d links, next %v", len(page.Links), page.Next)
	}
	get("/api/links?before=" + *page.Next)
	if len(page.Links) != 1 || page.Next != nil {
		t.Fatalf("last page: %d links, next %v", len(page.Links), page.Next)
	}
	c.want(http.StatusBadRequest, "GET", "/api/links?before=bogus", "")

	c.want(http.StatusNoContent, "DELETE", "/api/links/a000000", "")
	c.want(http.StatusNotFound, "DELETE", "/api/links/a000000", "")
	c.want(http.StatusNotFound, "DELETE", "/api/links/bobs000", "")
}

func TestRateLimits(t *testing.T) {
	c := &client{t: t, r: authRouter(&fakeStore{urls: map[string]string{}}, newFakeAccounts(), 2, 1)}
	const create = `{"long_url":"https://example.com","user_id":"u"}`
	c.want(http.StatusOK, "POST", "/create-short-url", create)
	if w := c.want(http.StatusTooManyRequests, "POST", "/create-short-url", create); w.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After = %q", w.Header().Get("Retry-After"))
	}
	c.want(http.StatusCreated, "POST", "/api/signup", alice)
	c.want(http.StatusOK, "POST", "/create-short-url", create) // the account has its own allowance
	c.want(http.StatusOK, "POST", "/api/login", alice)
	c.want(http.StatusTooManyRequests, "POST", "/api/login", alice)
}

func TestClientPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.7": "192.0.2.7", "::ffff:192.0.2.7": "::ffff:192.0.2.7", "2001:db8:1:2:3::4": "2001:db8:1:2::/64", "": "",
	} {
		if got := clientPrefix(in); got != want {
			t.Errorf("clientPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}
