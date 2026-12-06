package services

import (
	"context"
	"testing"
	"time"

	"arguehub/db"
	"arguehub/internal/testkit"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestMatchmakingPoolRequiresStartAndEloOverlap(t *testing.T) {
	ms := GetMatchmakingService()
	closeA, closeB := "mm-close-a", "mm-close-b"
	farA, farB := "mm-far-a", "mm-far-b"
	t.Cleanup(func() {
		ms.RemoveFromPool(closeA)
		ms.RemoveFromPool(closeB)
		ms.RemoveFromPool(farA)
		ms.RemoveFromPool(farB)
	})

	if err := ms.AddToPool(closeA, "CloseA", 2400); err != nil {
		t.Fatalf("add closeA: %v", err)
	}
	if err := ms.AddToPool(closeB, "CloseB", 2450); err != nil {
		t.Fatalf("add closeB: %v", err)
	}
	if poolContains(ms, closeA) || poolContains(ms, closeB) {
		t.Fatal("users should stay out of the active pool until matchmaking starts")
	}

	if err := ms.StartMatchmaking(closeA); err != nil {
		t.Fatalf("start closeA: %v", err)
	}
	if err := ms.StartMatchmaking(closeB); err != nil {
		t.Fatalf("start closeB: %v", err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		return !poolContains(ms, closeA) && !poolContains(ms, closeB)
	}, "overlapping ratings 2400 and 2450 should be matched and removed")

	// 2400 covers 2200-2600. 1800 covers 1600-2000. The ranges do not overlap.
	if err := ms.AddToPool(farA, "FarA", 2400); err != nil {
		t.Fatalf("add farA: %v", err)
	}
	if err := ms.AddToPool(farB, "FarB", 1800); err != nil {
		t.Fatalf("add farB: %v", err)
	}
	if err := ms.StartMatchmaking(farA); err != nil {
		t.Fatalf("start farA: %v", err)
	}
	if err := ms.StartMatchmaking(farB); err != nil {
		t.Fatalf("start farB: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if !poolContains(ms, farA) || !poolContains(ms, farB) {
		t.Fatal("ratings outside each other's tolerance should remain in the pool")
	}
}

func TestStartMatchmakingRejectsUnfinishedRoomParticipant(t *testing.T) {
	database := testkit.ConnectMongo(t)
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	if _, err := database.Collection("rooms").InsertOne(context.Background(), bson.M{
		"_id":          "existing-room",
		"unfinished":   true,
		"participants": []bson.M{{"id": "already-playing"}},
	}); err != nil {
		t.Fatalf("insert existing room: %v", err)
	}

	ms := &MatchmakingService{pool: make(map[string]*MatchmakingPool)}
	if err := ms.AddToPool("already-playing", "Player", 1200); err != nil {
		t.Fatalf("add to pool: %v", err)
	}
	if err := ms.StartMatchmaking("already-playing"); err == nil {
		t.Fatal("expected matchmaking admission to reject an unfinished room participant")
	}
	ms.mutex.RLock()
	started := ms.pool["already-playing"].StartedMatchmaking
	ms.mutex.RUnlock()
	if started {
		t.Fatal("rejected user must not enter the active matchmaking pool")
	}
}

func TestMatchedRoomUsesUnfinishedParticipantIndex(t *testing.T) {
	database := testkit.ConnectMongo(t)
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	ctx := context.Background()
	if _, err := database.Collection("rooms").InsertOne(ctx, bson.M{
		"_id":          "already-playing-room",
		"unfinished":   true,
		"participants": []bson.M{{"id": "already-playing"}},
	}); err != nil {
		t.Fatalf("insert existing room: %v", err)
	}

	ms := &MatchmakingService{pool: make(map[string]*MatchmakingPool)}
	ms.createRoomForMatch(
		&MatchmakingPool{UserID: "already-playing", Username: "A", Elo: 1200, StartedMatchmaking: true},
		&MatchmakingPool{UserID: "waiting-player", Username: "B", Elo: 1200, StartedMatchmaking: true},
	)
	if poolContains(ms, "already-playing") || !poolContains(ms, "waiting-player") {
		t.Fatal("only the user with an unfinished room should be removed from the requeued pair")
	}

	ms.createRoomForMatch(
		&MatchmakingPool{UserID: "new-player-a", Username: "C", Elo: 1200, StartedMatchmaking: true},
		&MatchmakingPool{UserID: "new-player-b", Username: "D", Elo: 1200, StartedMatchmaking: true},
	)
	var room bson.M
	if err := database.Collection("rooms").FindOne(ctx, bson.M{
		"participants.id": "new-player-a",
		"unfinished":      true,
	}).Decode(&room); err != nil {
		t.Fatalf("load matched room: %v", err)
	}
	participants, ok := room["participants"].(primitive.A)
	if !ok || len(participants) != 2 {
		t.Fatalf("matched room participants = %#v, want both users", room["participants"])
	}
}

func poolContains(ms *MatchmakingService, userID string) bool {
	for _, entry := range ms.GetPool() {
		if entry.UserID == userID {
			return true
		}
	}
	return false
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(message)
}
