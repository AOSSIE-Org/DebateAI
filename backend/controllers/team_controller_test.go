package controllers

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// The join filter is the atomic gate against concurrent joins exceeding
// MaxSize, so it must carry the capacity and not-already-member conditions
// itself rather than relying on an in-memory check.
func TestJoinTeamFilterCarriesCapacityAndMembershipConditions(t *testing.T) {
	teamID := primitive.NewObjectID()
	userID := primitive.NewObjectID()

	filter := joinTeamFilter(teamID, userID)

	if filter["_id"] != teamID {
		t.Errorf("filter _id = %v, want %v", filter["_id"], teamID)
	}
	memberCond, ok := filter["members.userId"].(bson.M)
	if !ok || memberCond["$ne"] != userID {
		t.Errorf("filter must exclude existing members, got %v", filter["members.userId"])
	}
	expr, ok := filter["$expr"].(bson.M)
	if !ok {
		t.Fatalf("filter must carry a $expr capacity condition, got %v", filter)
	}
	lt, ok := expr["$lt"].(bson.A)
	if !ok || len(lt) != 2 {
		t.Fatalf("capacity condition must be $size(members) < capacity, got %v", expr)
	}
}

func TestShouldRemoveFromMatchmaking(t *testing.T) {
	cases := []struct {
		members, maxSize int
		want             bool
	}{
		{1, 2, true},  // member left a queued 2-person team
		{2, 2, false}, // full team stays matchable
		{3, 4, true},  // short-handed 4-person team
		{4, 4, false},
		{2, 4, true},  // size raised above member count
		{3, 0, true},  // legacy team, default capacity 4
		{4, 0, false}, // legacy team at default capacity
	}
	for _, tc := range cases {
		if got := shouldRemoveFromMatchmaking(tc.members, tc.maxSize); got != tc.want {
			t.Errorf("shouldRemoveFromMatchmaking(%d, %d) = %v, want %v",
				tc.members, tc.maxSize, got, tc.want)
		}
	}
}
