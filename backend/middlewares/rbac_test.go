package middlewares

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"arguehub/internal/testkit"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func setupTestEnforcer(t *testing.T) {
	t.Helper()

	prev := enforcer
	t.Cleanup(func() {
		enforcer = prev
	})

	modelText := `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act
`
	m, err := model.NewModelFromString(modelText)
	if err != nil {
		t.Fatalf("create casbin model: %v", err)
	}
	e, err := casbin.NewEnforcer(m)
	if err != nil {
		t.Fatalf("create casbin enforcer: %v", err)
	}

	defaultPolicies := [][]string{
		{"admin", "debate", "delete"},
		{"admin", "comment", "delete"},
		{"admin", "user", "read"},
		{"admin", "analytics", "read"},
		{"moderator", "comment", "delete"},
		{"moderator", "user", "read"},
	}
	for _, p := range defaultPolicies {
		if _, err := e.AddPolicy(p); err != nil {
			t.Fatalf("add policy %v: %v", p, err)
		}
	}
	enforcer = e
}

func signTestAdminJWT(t *testing.T, claims jwt.MapClaims, secret string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signed
}

func TestRBACMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupTestEnforcer(t)

	cases := []struct {
		name       string
		setRole    bool
		roleVal    any
		resource   string
		action     string
		wantStatus int
	}{
		{name: "missing role in context", setRole: false, resource: "debate", action: "delete", wantStatus: http.StatusForbidden},
		{name: "non-string role in context", setRole: true, roleVal: 123, resource: "debate", action: "delete", wantStatus: http.StatusForbidden},
		{name: "unknown role denied", setRole: true, roleVal: "user", resource: "user", action: "read", wantStatus: http.StatusForbidden},
		{name: "moderator denied debate delete", setRole: true, roleVal: "moderator", resource: "debate", action: "delete", wantStatus: http.StatusForbidden},
		{name: "moderator denied analytics read", setRole: true, roleVal: "moderator", resource: "analytics", action: "read", wantStatus: http.StatusForbidden},
		{name: "moderator allowed comment delete", setRole: true, roleVal: "moderator", resource: "comment", action: "delete", wantStatus: http.StatusOK},
		{name: "admin allowed debate delete", setRole: true, roleVal: "admin", resource: "debate", action: "delete", wantStatus: http.StatusOK},
		{name: "admin allowed analytics read", setRole: true, roleVal: "admin", resource: "analytics", action: "read", wantStatus: http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.GET("/protected", func(c *gin.Context) {
				if tc.setRole {
					c.Set("adminRole", tc.roleVal)
				}
				c.Next()
			}, RBACMiddleware(tc.resource, tc.action), func(c *gin.Context) {
				c.Status(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestValidateAdminJWT(t *testing.T) {
	const secret = "test-admin-secret"

	t.Run("accepts valid token", func(t *testing.T) {
		tok := signTestAdminJWT(t, jwt.MapClaims{
			"sub": "admin@debateai.test",
			"exp": time.Now().Add(time.Hour).Unix(),
		}, secret)

		claims, err := validateAdminJWT(tok, secret)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if claims["sub"] != "admin@debateai.test" {
			t.Fatalf("sub = %v, want admin@debateai.test", claims["sub"])
		}
	})

	t.Run("rejects expired token", func(t *testing.T) {
		tok := signTestAdminJWT(t, jwt.MapClaims{
			"sub": "admin@debateai.test",
			"exp": time.Now().Add(-time.Minute).Unix(),
		}, secret)

		if _, err := validateAdminJWT(tok, secret); err == nil {
			t.Fatal("expected error for expired token")
		}
	})

	t.Run("rejects wrong secret", func(t *testing.T) {
		tok := signTestAdminJWT(t, jwt.MapClaims{
			"sub": "admin@debateai.test",
			"exp": time.Now().Add(time.Hour).Unix(),
		}, "other-secret")

		if _, err := validateAdminJWT(tok, secret); err == nil {
			t.Fatal("expected error for wrong secret")
		}
	})

	t.Run("rejects non-HMAC signing method", func(t *testing.T) {
		tok := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
			"sub": "admin@debateai.test",
			"exp": time.Now().Add(time.Hour).Unix(),
		})
		signed, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
		if err != nil {
			t.Fatalf("sign none token: %v", err)
		}

		if _, err := validateAdminJWT(signed, secret); err == nil {
			t.Fatal("expected error for none signing method")
		}
	})
}

func TestAdminAuthMiddleware_HeaderAndTokenGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", testkit.JWTSecret)
	cfgPath := testkit.ConfigPath()
	if cfgPath == "" {
		t.Fatal("test config path not found")
	}

	t.Run("missing config returns 500", func(t *testing.T) {
		r := gin.New()
		r.GET("/admin/test", AdminAuthMiddleware("nonexistent-config.yml"), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/test", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})

	r := gin.New()
	r.GET("/admin/test", AdminAuthMiddleware(cfgPath), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	noSubToken := signTestAdminJWT(t, jwt.MapClaims{
		"exp": time.Now().Add(time.Hour).Unix(),
	}, testkit.JWTSecret)

	cases := []struct {
		name       string
		authHeader string
		wantStatus int
		wantError  string
	}{
		{name: "missing header", authHeader: "", wantStatus: http.StatusUnauthorized, wantError: "Authorization header is required"},
		{name: "wrong scheme", authHeader: "Basic abc", wantStatus: http.StatusUnauthorized, wantError: "Invalid token format"},
		{name: "invalid jwt", authHeader: "Bearer not-a-jwt", wantStatus: http.StatusUnauthorized, wantError: "Invalid or expired token"},
		{name: "missing sub claim", authHeader: "Bearer " + noSubToken, wantStatus: http.StatusUnauthorized, wantError: "Invalid token claims"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/admin/test", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response body %q: %v", rec.Body.String(), err)
			}
			if got, _ := body["error"].(string); got != tc.wantError {
				t.Fatalf("error = %q, want %q", got, tc.wantError)
			}
		})
	}
}
