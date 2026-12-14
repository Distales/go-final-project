package api

import (
	"encoding/json"
	"github.com/Distales/go-final-project/pkg/db"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuthSessions(t *testing.T) {
	auth, err := NewAuth("test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token := auth.token(now)
	if !auth.valid(token, now) {
		t.Fatal("new token rejected")
	}
	if auth.valid(token, now.Add(9*time.Hour)) {
		t.Fatal("expired token accepted")
	}
	if auth.valid(token+"tampered", now) {
		t.Fatal("tampered token accepted")
	}
	other, _ := NewAuth("changed-password")
	if other.valid(token, now) {
		t.Fatal("token for previous password accepted")
	}
	handler := auth.Require(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	request := httptest.NewRequest("GET", "/api/tasks", nil)
	response := httptest.NewRecorder()
	handler(response, request)
	if response.Code != 401 {
		t.Fatalf("unauthenticated status %d", response.Code)
	}
	request.AddCookie(&http.Cookie{Name: "token", Value: token})
	response = httptest.NewRecorder()
	handler(response, request)
	if response.Code != 204 {
		t.Fatalf("authenticated status %d", response.Code)
	}
	for _, body := range []string{`{"password":"wrong"}`, `not json`} {
		response = httptest.NewRecorder()
		auth.SignIn(response, httptest.NewRequest("POST", "/api/signin", strings.NewReader(body)))
		if response.Code == 200 {
			t.Fatal("invalid sign-in accepted")
		}
	}
}

func TestAuthenticatedAPI(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store, "test-only-password", "web")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/task?id=1", "/api/tasks", "/api/task/done?id=1"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 401 {
			t.Fatalf("unprotected endpoint %s: %d", path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("POST", "/api/signin", strings.NewReader(`{"password":"test-only-password"}`)))
	if response.Code != 200 {
		t.Fatalf("sign-in failed: %s", response.Body.String())
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Token == "" {
		t.Fatal("missing token")
	}
	request := httptest.NewRequest("GET", "/api/tasks", nil)
	request.AddCookie(&http.Cookie{Name: "token", Value: result.Token})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 || strings.TrimSpace(response.Body.String()) != `{"tasks":[]}` {
		t.Fatalf("list failed: %d %s", response.Code, response.Body.String())
	}
}
