package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"arguehub/db"
	"arguehub/internal/testkit"
	"arguehub/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func performGamificationReq(router *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
	data, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewBuffer(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestGamificationHandlersRequireAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := primitive.NewObjectID()

	for _, tc := range []struct {
		name       string
		setupCtx   func(c *gin.Context)
		badgeBody  map[string]any
		scoreBody  map[string]any
		wantStatus int
	}{
		{
			name: "regular authenticated user is forbidden from self-awarding",
			setupCtx: func(c *gin.Context) {
				c.Set("userID", userID)
				c.Set("email", "player@example.com")
			},
			badgeBody:  map[string]any{"badgeName": "FirstWin"},
			scoreBody:  map[string]any{"points": 1000, "action": "debate_win"},
			wantStatus: http.StatusForbidden,
		},
		{
			name: "moderator cannot award badges or update scores directly",
			setupCtx: func(c *gin.Context) {
				c.Set("adminID", primitive.NewObjectID())
				c.Set("adminRole", "moderator")
			},
			badgeBody:  map[string]any{"userId": userID.Hex(), "badgeName": "FirstWin"},
			scoreBody:  map[string]any{"userId": userID.Hex(), "points": 500, "action": "debate_win"},
			wantStatus: http.StatusForbidden,
		},
		{
			name: "admin passes auth and reaches payload validation",
			setupCtx: func(c *gin.Context) {
				c.Set("adminID", primitive.NewObjectID())
				c.Set("adminRole", "admin")
			},
			badgeBody:  map[string]any{"userId": userID.Hex(), "badgeName": "InvalidBadge"},
			scoreBody:  map[string]any{"userId": userID.Hex(), "points": 500, "action": "invalid_action"},
			wantStatus: http.StatusBadRequest,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				tc.setupCtx(c)
				c.Next()
			})
			router.POST("/award-badge", AwardBadge)
			router.POST("/update-score", UpdateScore)

			badgeRec := performGamificationReq(router, http.MethodPost, "/award-badge", tc.badgeBody)
			if badgeRec.Code != tc.wantStatus {
				t.Fatalf("AwardBadge status = %d, want %d, body = %s", badgeRec.Code, tc.wantStatus, badgeRec.Body.String())
			}

			scoreRec := performGamificationReq(router, http.MethodPost, "/update-score", tc.scoreBody)
			if scoreRec.Code != tc.wantStatus {
				t.Fatalf("UpdateScore status = %d, want %d, body = %s", scoreRec.Code, tc.wantStatus, scoreRec.Body.String())
			}
		})
	}
}

func TestCheckRateLimitFailsClosedWithoutDatabase(t *testing.T) {
	prevDB := db.MongoDatabase
	db.MongoDatabase = nil
	t.Cleanup(func() { db.MongoDatabase = prevDB })

	if allowed := checkRateLimit(primitive.NewObjectID(), "debate_win"); allowed {
		t.Fatal("checkRateLimit returned true when MongoDatabase is nil; expected fail-closed false")
	}
}

func TestCheckRateLimitConcurrentAtomicity(t *testing.T) {
	database := testkit.ConnectMongo(t)
	userID := primitive.NewObjectID()

	const totalGoroutines = 30
	var allowedCount atomic.Int32
	var startGate sync.WaitGroup
	var workers sync.WaitGroup
	startGate.Add(1)

	for i := 0; i < totalGoroutines; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			startGate.Wait()
			if checkRateLimit(userID, "debate_win") {
				allowedCount.Add(1)
			}
		}()
	}

	startGate.Done()
	workers.Wait()

	if got := int(allowedCount.Load()); got != maxRequestsPerWindow {
		t.Fatalf("concurrent allowed count = %d, want exactly %d", got, maxRequestsPerWindow)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	windowCount, err := database.Collection("rate_limits").CountDocuments(ctx, bson.M{"userId": userID, "action": "debate_win"})
	if err != nil {
		t.Fatalf("count rate_limits docs: %v", err)
	}
	if windowCount != 1 {
		t.Fatalf("rate_limits doc count = %d, want 1 unique window document", windowCount)
	}
}

func TestAdminAwardBadgePreventsDuplicateBadgesWithMongo(t *testing.T) {
	database := testkit.ConnectMongo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	targetID := primitive.NewObjectID()
	adminID := primitive.NewObjectID()
	if _, err := database.Collection("users").InsertOne(ctx, models.User{
		ID:          targetID,
		Email:       "target@example.com",
		DisplayName: "TargetUser",
		IsVerified:  true,
		Badges:      []string{},
	}); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("adminID", adminID)
		c.Set("adminEmail", "admin@example.com")
		c.Set("adminRole", "admin")
		c.Next()
	})
	router.POST("/admin/award-badge", AwardBadge)

	const concurrentCalls = 5
	var okCount, conflictCount atomic.Int32
	var start sync.WaitGroup
	var wg sync.WaitGroup
	start.Add(1)

	for i := 0; i < concurrentCalls; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start.Wait()
			rec := performGamificationReq(router, http.MethodPost, "/admin/award-badge", map[string]any{
				"userId":    targetID.Hex(),
				"badgeName": "FirstWin",
			})
			switch rec.Code {
			case http.StatusOK:
				okCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected status %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}

	start.Done()
	wg.Wait()

	if okCount.Load() != 1 || conflictCount.Load() != concurrentCalls-1 {
		t.Fatalf("ok=%d conflict=%d, want ok=1 conflict=%d", okCount.Load(), conflictCount.Load(), concurrentCalls-1)
	}

	var updated models.User
	if err := database.Collection("users").FindOne(ctx, bson.M{"_id": targetID}).Decode(&updated); err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if len(updated.Badges) != 1 || updated.Badges[0] != "FirstWin" {
		t.Fatalf("badges = %v, want [FirstWin]", updated.Badges)
	}
}
