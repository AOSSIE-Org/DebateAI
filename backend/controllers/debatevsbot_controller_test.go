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

func performBotReq(router *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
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

func TestConcedeAndJudgeDebateFailClosedWithoutDatabase(t *testing.T) {
	prevDB := db.MongoDatabase
	prevCol := db.DebateVsBotCollection
	db.MongoDatabase = nil
	db.DebateVsBotCollection = nil
	t.Cleanup(func() {
		db.MongoDatabase = prevDB
		db.DebateVsBotCollection = prevCol
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("email", "player@example.com")
		c.Next()
	})
	router.POST("/vsbot/concede", ConcedeDebate)
	router.POST("/vsbot/judge", JudgeDebate)

	rec := performBotReq(router, http.MethodPost, "/vsbot/concede", map[string]any{
		"debateId": primitive.NewObjectID().Hex(),
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("concede without db status = %d, want 500, body = %s", rec.Code, rec.Body.String())
	}

	rec = performBotReq(router, http.MethodPost, "/vsbot/judge", map[string]any{
		"history": []models.Message{{Sender: "User", Text: "Opening"}},
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("judge without db status = %d, want 500, body = %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateDebateVsBotOutcomeValidationWithoutDB(t *testing.T) {
	prevCol := db.DebateVsBotCollection
	db.DebateVsBotCollection = nil
	t.Cleanup(func() { db.DebateVsBotCollection = prevCol })

	if err := db.UpdateDebateVsBotOutcome("user@example.com", "User wins"); err == nil {
		t.Fatal("expected error when DebateVsBotCollection is nil")
	}
}

func TestConcedeDebateOwnershipAndIdempotency(t *testing.T) {
	database := testkit.ConnectMongo(t)
	prevCol := db.DebateVsBotCollection
	db.DebateVsBotCollection = database.Collection("debates_vs_bot")
	t.Cleanup(func() { db.DebateVsBotCollection = prevCol })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ownerID := primitive.NewObjectID()
	attackerID := primitive.NewObjectID()
	if _, err := database.Collection("users").InsertMany(ctx, []any{
		models.User{ID: ownerID, Email: "bot-owner@example.com", DisplayName: "Owner", IsVerified: true, Score: 0},
		models.User{ID: attackerID, Email: "bot-attacker@example.com", DisplayName: "Attacker", IsVerified: true, Score: 0},
	}); err != nil {
		t.Fatalf("seed users: %v", err)
	}

	debateID := primitive.NewObjectID()
	if _, err := database.Collection("debates_vs_bot").InsertOne(ctx, models.DebateVsBot{
		ID:        debateID,
		Email:     "bot-owner@example.com",
		BotName:   "Expert Emma",
		Topic:     "Climate Policy",
		Stance:    "for",
		CreatedAt: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("seed debate: %v", err)
	}

	gin.SetMode(gin.TestMode)
	makeRouter := func(email string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("email", email)
			c.Next()
		})
		r.POST("/vsbot/concede", ConcedeDebate)
		return r
	}

	// 1. Another user cannot concede the owner's debate (IDOR blocked)
	attackerRouter := makeRouter("bot-attacker@example.com")
	rec := performBotReq(attackerRouter, http.MethodPost, "/vsbot/concede", map[string]any{
		"debateId": debateID.Hex(),
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("attacker concede status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}

	// 2. Concurrent concessions by the owner only succeed once
	ownerRouter := makeRouter("bot-owner@example.com")
	const workers = 5
	var okCount, conflictCount atomic.Int32
	var gate sync.WaitGroup
	var wg sync.WaitGroup
	gate.Add(1)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate.Wait()
			r := performBotReq(ownerRouter, http.MethodPost, "/vsbot/concede", map[string]any{
				"debateId": debateID.Hex(),
			})
			switch r.Code {
			case http.StatusOK:
				okCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected concede status %d: %s", r.Code, r.Body.String())
			}
		}()
	}
	gate.Done()
	wg.Wait()

	if okCount.Load() != 1 || conflictCount.Load() != workers-1 {
		t.Fatalf("ok=%d conflict=%d, want ok=1 conflict=%d", okCount.Load(), conflictCount.Load(), workers-1)
	}

	var owner models.User
	if err := database.Collection("users").FindOne(ctx, bson.M{"_id": ownerID}).Decode(&owner); err != nil {
		t.Fatalf("reload owner: %v", err)
	}
	if owner.Score != 10 {
		t.Fatalf("owner score = %d, want 10 (single concession loss reward)", owner.Score)
	}
}

func TestUpdateDebateVsBotOutcomePersistsLatestDebateAndJudgeGuards(t *testing.T) {
	database := testkit.ConnectMongo(t)
	prevCol := db.DebateVsBotCollection
	db.DebateVsBotCollection = database.Collection("debates_vs_bot")
	t.Cleanup(func() { db.DebateVsBotCollection = prevCol })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ownerID := primitive.NewObjectID()
	otherID := primitive.NewObjectID()
	if _, err := database.Collection("users").InsertMany(ctx, []any{
		models.User{ID: ownerID, Email: "judge-owner@example.com", DisplayName: "JudgeOwner", IsVerified: true},
		models.User{ID: otherID, Email: "judge-other@example.com", DisplayName: "JudgeOther", IsVerified: true},
	}); err != nil {
		t.Fatalf("seed users: %v", err)
	}

	olderID := primitive.NewObjectID()
	newerID := primitive.NewObjectID()
	if _, err := database.Collection("debates_vs_bot").InsertMany(ctx, []any{
		models.DebateVsBot{ID: olderID, Email: "judge-owner@example.com", Topic: "Old Topic", CreatedAt: 100},
		models.DebateVsBot{ID: newerID, Email: "judge-owner@example.com", Topic: "New Topic", CreatedAt: 200},
	}); err != nil {
		t.Fatalf("seed debates: %v", err)
	}

	// UpdateDebateVsBotOutcome must match by email and update the latest debate
	if err := db.UpdateDebateVsBotOutcome("judge-owner@example.com", "User wins"); err != nil {
		t.Fatalf("UpdateDebateVsBotOutcome error = %v", err)
	}

	var older, newer models.DebateVsBot
	_ = database.Collection("debates_vs_bot").FindOne(ctx, bson.M{"_id": olderID}).Decode(&older)
	_ = database.Collection("debates_vs_bot").FindOne(ctx, bson.M{"_id": newerID}).Decode(&newer)
	if older.Outcome != "" {
		t.Fatalf("older debate outcome = %q, want empty", older.Outcome)
	}
	if newer.Outcome != "User wins" {
		t.Fatalf("newer debate outcome = %q, want User wins", newer.Outcome)
	}

	// JudgeDebate rejects re-judging already completed latest debate (409) and cross-user debateId (403)
	gin.SetMode(gin.TestMode)
	makeJudgeRouter := func(email string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("email", email)
			c.Next()
		})
		r.POST("/vsbot/judge", JudgeDebate)
		return r
	}

	ownerRouter := makeJudgeRouter("judge-owner@example.com")
	rec := performBotReq(ownerRouter, http.MethodPost, "/vsbot/judge", map[string]any{
		"history": []models.Message{{Sender: "User", Text: "Argument"}},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("re-judge latest completed debate status = %d, want 409, body = %s", rec.Code, rec.Body.String())
	}

	otherRouter := makeJudgeRouter("judge-other@example.com")
	rec = performBotReq(otherRouter, http.MethodPost, "/vsbot/judge", map[string]any{
		"debateId": olderID.Hex(),
		"history":  []models.Message{{Sender: "User", Text: "Argument"}},
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("other user judging owner's debateId status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}

	// Empty history rejected with 400
	rec = performBotReq(ownerRouter, http.MethodPost, "/vsbot/judge", map[string]any{
		"history": []models.Message{},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty history status = %d, want 400, body = %s", rec.Code, rec.Body.String())
	}
}
