package identity

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
)

func TestSessionCookiePairSetsReadableCSRFToken(t *testing.T) {
	handler := &Handler{
		service: &Service{
			cfg: config.AuthConfig{
				CookieName:   "mv_session_test",
				SecureCookie: false,
			},
		},
	}
	expiresAt := time.Now().UTC().Add(time.Hour)
	recorder := httptest.NewRecorder()

	handler.setSessionCookie(recorder, SessionCredentials{
		SessionToken: "session-token",
		CSRFToken:    "csrf-token",
		ExpiresAt:    expiresAt,
	})

	cookies := recorder.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("cookie count = %d, want 2", len(cookies))
	}
	if cookies[0].Name != "mv_session_test" || !cookies[0].HttpOnly {
		t.Fatalf("session cookie = %#v", cookies[0])
	}
	if cookies[1].Name != "mv_session_test_csrf" || cookies[1].HttpOnly {
		t.Fatalf("CSRF cookie = %#v", cookies[1])
	}
	if cookies[1].Value != "csrf-token" {
		t.Fatalf("CSRF cookie value = %q", cookies[1].Value)
	}
}

func TestClearSessionCookiePairExpiresBothCookies(t *testing.T) {
	handler := &Handler{
		service: &Service{
			cfg: config.AuthConfig{
				CookieName:   "mv_session_test",
				SecureCookie: false,
			},
		},
	}
	recorder := httptest.NewRecorder()

	handler.clearSessionCookie(recorder)

	cookies := recorder.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("cookie count = %d, want 2", len(cookies))
	}
	for _, cookie := range cookies {
		if cookie.MaxAge >= 0 {
			t.Fatalf("cookie %q MaxAge = %d, want negative", cookie.Name, cookie.MaxAge)
		}
		if cookie.Value != "" {
			t.Fatalf("cookie %q value = %q, want empty", cookie.Name, cookie.Value)
		}
		if cookie.Name != "mv_session_test" && cookie.Name != "mv_session_test_csrf" {
			t.Fatalf("unexpected cookie name %q", cookie.Name)
		}
		if cookie.Name == "mv_session_test" && !cookie.HttpOnly {
			t.Fatalf("session cookie should remain HttpOnly")
		}
		if cookie.Name == "mv_session_test_csrf" && cookie.HttpOnly {
			t.Fatalf("CSRF cookie should remain readable")
		}
	}
}

func TestSessionCookiePairUsesSecureFlagInProductionConfiguration(t *testing.T) {
	handler := &Handler{
		service: &Service{
			cfg: config.AuthConfig{
				CookieName:   "mv_session_test",
				SecureCookie: true,
			},
		},
	}
	recorder := httptest.NewRecorder()
	handler.setSessionCookie(recorder, SessionCredentials{
		SessionToken: "session-token",
		CSRFToken:    "csrf-token",
		ExpiresAt:    time.Now().UTC().Add(time.Hour),
	})

	for _, cookie := range recorder.Result().Cookies() {
		if !cookie.Secure {
			t.Fatalf("cookie %q is not Secure", cookie.Name)
		}
		if cookie.Path != "/" {
			t.Fatalf("cookie %q path = %q", cookie.Name, cookie.Path)
		}
		if cookie.SameSite != http.SameSiteLaxMode {
			t.Fatalf("cookie %q SameSite = %v", cookie.Name, cookie.SameSite)
		}
	}
}
