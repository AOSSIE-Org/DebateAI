package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"arguehub/db"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestGetFollowersAndFollowingHandlers_SanitizeResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	tests := []struct {
		name        string
		handler     gin.HandlerFunc
		responseKey string
	}{
		{
			name:        "GetFollowersHandler",
			handler:     GetFollowersHandler,
			responseKey: "followers",
		},
		{
			name:        "GetFollowingHandler",
			handler:     GetFollowingHandler,
			responseKey: "following",
		},
	}

	for _, tc := range tests {
		mt.Run(tc.name+"_Sanitized", func(mt *mtest.T) {
			originalDB := db.MongoDatabase
			db.MongoDatabase = mt.DB
			mt.Cleanup(func() { db.MongoDatabase = originalDB })

			targetUserID := primitive.NewObjectID()
			otherUserID := primitive.NewObjectID()

			followDoc := bson.D{
				{Key: "_id", Value: primitive.NewObjectID()},
				{Key: "followerId", Value: otherUserID},
				{Key: "followingId", Value: targetUserID},
			}
			userDoc := bson.D{
				{Key: "_id", Value: otherUserID},
				{Key: "email", Value: "secret@example.com"},
				{Key: "displayName", Value: "Public User"},
				{Key: "password", Value: "$2a$10$secrethash"},
				{Key: "verificationCode", Value: "123456"},
				{Key: "resetPasswordCode", Value: "654321"},
			}

			mt.AddMockResponses(
				mtest.CreateCursorResponse(0, "arguehub.user_follows", mtest.FirstBatch, followDoc),
				mtest.CreateCursorResponse(0, "arguehub.users", mtest.FirstBatch, userDoc),
			)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/test/"+targetUserID.Hex(), nil)
			c.Params = gin.Params{{Key: "userId", Value: targetUserID.Hex()}}

			tc.handler(c)

			if w.Code != http.StatusOK {
				mt.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
			}

			var body map[string][]map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				mt.Fatalf("failed to decode response JSON: %v", err)
			}

			items := body[tc.responseKey]
			if len(items) != 1 {
				mt.Fatalf("expected 1 item in %q, got %d", tc.responseKey, len(items))
			}

			forbiddenFields := []string{
				"password",
				"Password",
				"email",
				"Email",
				"verificationCode",
				"VerificationCode",
				"verificationCodeExpiry",
				"VerificationCodeExpiry",
				"verificationCodeSentAt",
				"VerificationCodeSentAt",
				"resetPasswordCode",
				"ResetPasswordCode",
				"resetPasswordCodeExpiry",
				"ResetPasswordCodeExpiry",
			}
			for _, field := range forbiddenFields {
				if _, exists := items[0][field]; exists {
					mt.Errorf("sensitive field %q leaked in %s response", field, tc.name)
				}
			}
		})

		mt.Run(tc.name+"_EmptyReturnsArray", func(mt *mtest.T) {
			originalDB := db.MongoDatabase
			db.MongoDatabase = mt.DB
			mt.Cleanup(func() { db.MongoDatabase = originalDB })

			targetUserID := primitive.NewObjectID()

			mt.AddMockResponses(
				mtest.CreateCursorResponse(0, "arguehub.user_follows", mtest.FirstBatch),
			)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/test/"+targetUserID.Hex(), nil)
			c.Params = gin.Params{{Key: "userId", Value: targetUserID.Hex()}}

			tc.handler(c)

			if w.Code != http.StatusOK {
				mt.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
			}

			var raw map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
				mt.Fatalf("failed to decode response JSON: %v", err)
			}

			if string(raw[tc.responseKey]) != "[]" {
				mt.Fatalf("expected %q to be [], got %s", tc.responseKey, string(raw[tc.responseKey]))
			}
		})
	}
}
