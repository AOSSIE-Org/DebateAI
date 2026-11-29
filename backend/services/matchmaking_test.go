package services

import (
	"testing"
	"time"
)

// These tests share the matchmaking singleton with every other test in the
// package, so each one uses its own user IDs, removes them when it finishes,
// and only makes assertions about its own users.

func TestMatchmakingService(t *testing.T) {
	ms := GetMatchmakingService()
	alice, bob := "mm-svc-alice", "mm-svc-bob"
	t.Cleanup(func() {
		ms.RemoveFromPool(alice)
		ms.RemoveFromPool(bob)
	})

	// 1200 covers 1000-1400 and 2000 covers 1800-2200. The ranges do not
	// overlap, so the background matcher can never pair these two users and
	// remove them while the test is checking the pool.
	if err := ms.AddToPool(alice, "Alice", 1200); err != nil {
		t.Fatalf("Failed to add Alice to pool: %v", err)
	}
	if err := ms.AddToPool(bob, "Bob", 2000); err != nil {
		t.Fatalf("Failed to add Bob to pool: %v", err)
	}

	if poolContains(ms, alice) || poolContains(ms, bob) {
		t.Fatal("Users should not be in the active pool before they start matchmaking")
	}

	if err := ms.StartMatchmaking(alice); err != nil {
		t.Fatalf("Failed to start matchmaking for Alice: %v", err)
	}
	if !poolContains(ms, alice) {
		t.Error("Expected Alice in pool after starting matchmaking")
	}
	if poolContains(ms, bob) {
		t.Error("Bob should not be in the active pool before he starts matchmaking")
	}

	if err := ms.StartMatchmaking(bob); err != nil {
		t.Fatalf("Failed to start matchmaking for Bob: %v", err)
	}
	if !poolContains(ms, alice) || !poolContains(ms, bob) {
		t.Error("Expected Alice and Bob in pool after both started matchmaking")
	}

	ms.RemoveFromPool(alice)
	if poolContains(ms, alice) {
		t.Error("Expected Alice to be gone after RemoveFromPool")
	}
	if !poolContains(ms, bob) {
		t.Error("Removing Alice should not remove Bob")
	}

	ms.UpdateActivity(bob)
	if !poolContains(ms, bob) {
		t.Error("Expected Bob to stay in pool after an activity update")
	}
}

func TestEloTolerance(t *testing.T) {
	ms := GetMatchmakingService()
	alice, bob, charlie := "mm-elo-alice", "mm-elo-bob", "mm-elo-charlie"
	t.Cleanup(func() {
		ms.RemoveFromPool(alice)
		ms.RemoveFromPool(bob)
		ms.RemoveFromPool(charlie)
	})

	ms.AddToPool(alice, "Alice", 1200)    // Range: 1000-1400
	ms.AddToPool(bob, "Bob", 1250)        // Range: 1050-1450
	ms.AddToPool(charlie, "Charlie", 700) // Range: 500-900, no overlap with Alice or Bob

	if poolContains(ms, alice) || poolContains(ms, bob) || poolContains(ms, charlie) {
		t.Fatal("Users should not be in the active pool before they start matchmaking")
	}

	if err := ms.StartMatchmaking(alice); err != nil {
		t.Fatalf("Failed to start matchmaking for Alice: %v", err)
	}
	if err := ms.StartMatchmaking(bob); err != nil {
		t.Fatalf("Failed to start matchmaking for Bob: %v", err)
	}

	// Matching runs in a goroutine, so wait for it instead of sleeping a fixed time.
	waitUntil(t, 2*time.Second, func() bool {
		return !poolContains(ms, alice) && !poolContains(ms, bob)
	}, "Alice and Bob have overlapping ranges and should be matched and removed")

	if err := ms.StartMatchmaking(charlie); err != nil {
		t.Fatalf("Failed to start matchmaking for Charlie: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if !poolContains(ms, charlie) {
		t.Error("Charlie has no compatible opponent and should stay in the pool")
	}
}
