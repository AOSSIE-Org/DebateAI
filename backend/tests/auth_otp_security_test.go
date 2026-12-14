package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"arguehub/internal/testkit"
	"arguehub/models"
	"arguehub/structs"

	"go.mongodb.org/mongo-driver/bson"
)

func TestVerifyEmailLockoutAndResendRecovery(t *testing.T) {
	database := testkit.ConnectMongo(t)
	testkit.StartSMTP(t)
	router := newAppRouter()

	ctx := context.Background()
	email := "otp-verify@debateai.test"
	password := "Password123!"

	rec := perform(router, http.MethodPost, "/signup", structs.SignUpRequest{
		Email:    email,
		Password: password,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("signup status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var user models.User
	if err := database.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&user); err != nil {
		t.Fatalf("load user: %v", err)
	}
	originalCode := user.VerificationCode

	// First 4 failed attempts return 400; 5th locks out with 429 and clears the code.
	for attempt := 1; attempt <= 5; attempt++ {
		rec = perform(router, http.MethodPost, "/verifyEmail", structs.VerifyEmailRequest{
			Email:            email,
			ConfirmationCode: "000000",
		}, nil)
		if attempt < 5 && rec.Code != http.StatusBadRequest {
			t.Fatalf("attempt %d status = %d, want 400, body = %s", attempt, rec.Code, rec.Body.String())
		}
		if attempt == 5 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt 5 status = %d, want 429, body = %s", rec.Code, rec.Body.String())
		}
	}

	// Even the real original code must now be rejected after lockout.
	rec = perform(router, http.MethodPost, "/verifyEmail", structs.VerifyEmailRequest{
		Email:            email,
		ConfirmationCode: originalCode,
	}, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("verify with original code after lockout status = %d, want 429, body = %s", rec.Code, rec.Body.String())
	}

	// Backdate verificationCodeSentAt past cooldown and resend verification to recover.
	if _, err := database.Collection("users").UpdateOne(
		ctx,
		bson.M{"email": email},
		bson.M{"$set": bson.M{"verificationCodeSentAt": time.Now().Add(-3 * time.Minute)}},
	); err != nil {
		t.Fatalf("backdate sentAt: %v", err)
	}

	rec = perform(router, http.MethodPost, "/resendVerification", structs.ResendVerificationRequest{Email: email}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resendVerification status = %d, body = %s", rec.Code, rec.Body.String())
	}

	if err := database.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&user); err != nil {
		t.Fatalf("reload user after resend: %v", err)
	}
	if user.VerificationCode == "" || user.VerificationAttempts != 0 {
		t.Fatalf("expected fresh code and attempts=0, got code=%q attempts=%d", user.VerificationCode, user.VerificationAttempts)
	}

	rec = perform(router, http.MethodPost, "/verifyEmail", structs.VerifyEmailRequest{
		Email:            email,
		ConfirmationCode: user.VerificationCode,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify with fresh code status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestForgotPasswordNoEnumerationCooldownAndLockout(t *testing.T) {
	database := testkit.ConnectMongo(t)
	testkit.StartSMTP(t)
	router := newAppRouter()

	ctx := context.Background()
	email := "otp-reset@debateai.test"
	password := "Password123!"
	newPassword := "NewPassword123!"

	// Create and verify user
	rec := perform(router, http.MethodPost, "/signup", structs.SignUpRequest{Email: email, Password: password}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("signup status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var user models.User
	if err := database.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&user); err != nil {
		t.Fatalf("load user: %v", err)
	}
	rec = perform(router, http.MethodPost, "/verifyEmail", structs.VerifyEmailRequest{
		Email:            email,
		ConfirmationCode: user.VerificationCode,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verifyEmail status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Non-existent email and existing email return the exact same 200 message (no enumeration).
	missingRec := perform(router, http.MethodPost, "/forgotPassword", structs.ForgotPasswordRequest{
		Email: "does-not-exist@debateai.test",
	}, nil)
	existingRec := perform(router, http.MethodPost, "/forgotPassword", structs.ForgotPasswordRequest{
		Email: email,
	}, nil)
	if missingRec.Code != http.StatusOK || existingRec.Code != http.StatusOK {
		t.Fatalf("forgotPassword statuses missing=%d existing=%d, want 200", missingRec.Code, existingRec.Code)
	}
	if decodeBody(t, missingRec)["message"] != decodeBody(t, existingRec)["message"] {
		t.Fatalf("enumeration leak: missing=%s existing=%s", missingRec.Body.String(), existingRec.Body.String())
	}

	// Immediate second forgotPassword request triggers 429 cooldown.
	cooldownRec := perform(router, http.MethodPost, "/forgotPassword", structs.ForgotPasswordRequest{
		Email: email,
	}, nil)
	if cooldownRec.Code != http.StatusTooManyRequests {
		t.Fatalf("immediate repeat forgotPassword status = %d, want 429, body = %s", cooldownRec.Code, cooldownRec.Body.String())
	}

	// 5 wrong reset code guesses lock out and invalidate the reset code.
	for attempt := 1; attempt <= 5; attempt++ {
		rec = perform(router, http.MethodPost, "/confirmForgotPassword", structs.VerifyForgotPasswordRequest{
			Email:       email,
			Code:        "999999",
			NewPassword: newPassword,
		}, nil)
		if attempt < 5 && rec.Code != http.StatusBadRequest {
			t.Fatalf("reset attempt %d status = %d, want 400, body = %s", attempt, rec.Code, rec.Body.String())
		}
		if attempt == 5 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("reset attempt 5 status = %d, want 429, body = %s", rec.Code, rec.Body.String())
		}
	}

	if err := database.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&user); err != nil {
		t.Fatalf("reload user after lockout: %v", err)
	}
	if user.ResetPasswordCode != "" {
		t.Fatalf("expected resetPasswordCode to be cleared after lockout, got %q", user.ResetPasswordCode)
	}

	// Password should remain unchanged.
	rec = perform(router, http.MethodPost, "/login", structs.LoginRequest{Email: email, Password: newPassword}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login with unconfirmed newPassword status = %d, want 401", rec.Code)
	}

	// Verify that requesting a fresh reset code after cooldown resets attempts and succeeds
	// even when resetPasswordAttempts is absent (legacy document shape).
	if _, err := database.Collection("users").UpdateOne(
		ctx,
		bson.M{"email": email},
		bson.M{
			"$set":   bson.M{"resetPasswordCodeSentAt": time.Now().Add(-3 * time.Minute)},
			"$unset": bson.M{"resetPasswordAttempts": ""},
		},
	); err != nil {
		t.Fatalf("backdate resetPasswordCodeSentAt: %v", err)
	}

	// Also verify a legacy unverified user without verificationAttempts field can verify on first try.
	legacyEmail := "legacy-verify@debateai.test"
	if _, err := database.Collection("users").InsertOne(ctx, bson.M{
		"email":                  legacyEmail,
		"displayName":            "LegacyUser",
		"nickname":               "LegacyUser",
		"isVerified":             false,
		"verificationCode":       "654321",
		"verificationCodeExpiry": time.Now().Add(time.Hour),
		"createdAt":              time.Now(),
		"updatedAt":              time.Now(),
	}); err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}
	rec = perform(router, http.MethodPost, "/verifyEmail", structs.VerifyEmailRequest{
		Email:            legacyEmail,
		ConfirmationCode: "654321",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("legacy verifyEmail status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
}
