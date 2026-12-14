package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"arguehub/db"
	"arguehub/internal/testkit"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
)

func TestConstantTimeCodeMatch(t *testing.T) {
	if !constantTimeCodeMatch("123456", "123456") {
		t.Fatal("expected matching codes to return true")
	}
	for _, tc := range []struct {
		name     string
		expected string
		actual   string
	}{
		{name: "empty expected", expected: "", actual: "123456"},
		{name: "empty actual", expected: "123456", actual: ""},
		{name: "both empty", expected: "", actual: ""},
		{name: "length mismatch", expected: "123456", actual: "12345"},
		{name: "different code", expected: "123456", actual: "654321"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if constantTimeCodeMatch(tc.expected, tc.actual) {
				t.Fatalf("expected constantTimeCodeMatch(%q, %q) = false", tc.expected, tc.actual)
			}
		})
	}
}

func TestOTPEndpointsFailClosedWithoutDatabase(t *testing.T) {
	t.Setenv("CONFIG_PATH", testkit.ConfigPath())
	t.Setenv("JWT_SECRET", testkit.JWTSecret)

	prevDB := db.MongoDatabase
	db.MongoDatabase = nil
	t.Cleanup(func() { db.MongoDatabase = prevDB })

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/verifyEmail", VerifyEmail)
	router.POST("/forgotPassword", ForgotPassword)
	router.POST("/confirmForgotPassword", VerifyForgotPassword)
	router.POST("/resendVerification", ResendVerification)

	cases := []struct {
		path string
		body map[string]any
	}{
		{path: "/verifyEmail", body: map[string]any{"email": "user@example.com", "confirmationCode": "123456"}},
		{path: "/forgotPassword", body: map[string]any{"email": "user@example.com"}},
		{path: "/confirmForgotPassword", body: map[string]any{"email": "user@example.com", "code": "123456", "newPassword": "Password123!"}},
		{path: "/resendVerification", body: map[string]any{"email": "user@example.com"}},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			payload, _ := json.Marshal(tc.body)
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBuffer(payload))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("%s status = %d, want 500, body = %s", tc.path, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestVerifyForgotPasswordSucceedsWhenAttemptsMissingOrZero(t *testing.T) {
	t.Setenv("CONFIG_PATH", testkit.ConfigPath())
	t.Setenv("JWT_SECRET", testkit.JWTSecret)

	database := testkit.ConnectMongo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	email := "legacy-reset@debateai.test"
	hashed := hashResetCode("246810", testkit.JWTSecret)
	if _, err := database.Collection("users").InsertOne(ctx, bson.M{
		"email":                   email,
		"displayName":             "LegacyReset",
		"nickname":                "LegacyReset",
		"isVerified":              true,
		"resetPasswordCode":       hashed,
		"resetPasswordCodeExpiry": time.Now().Add(10 * time.Minute),
		"createdAt":               time.Now(),
		"updatedAt":               time.Now(),
	}); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/confirmForgotPassword", VerifyForgotPassword)

	payload, _ := json.Marshal(map[string]any{
		"email":       email,
		"code":        "246810",
		"newPassword": "NewPassword123!",
	})
	req := httptest.NewRequest(http.MethodPost, "/confirmForgotPassword", bytes.NewBuffer(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("confirmForgotPassword status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
}
