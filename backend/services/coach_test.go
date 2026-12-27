package services

import (
	"context"
	"testing"

	"arguehub/internal/testkit"
	"arguehub/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestUpdateUserPointsIncrementsScore(t *testing.T) {
	database := testkit.ConnectMongo(t)
	users := database.Collection("users")
	ctx := context.Background()

	user := models.User{ID: primitive.NewObjectID(), Email: "coach@debateai.test", Score: 100}
	other := models.User{ID: primitive.NewObjectID(), Email: "other@debateai.test", Score: 100}
	if _, err := users.InsertMany(ctx, []any{user, other}); err != nil {
		t.Fatalf("insert users: %v", err)
	}

	for _, points := range []int{50, 7} {
		if err := UpdateUserPoints(user.ID, points); err != nil {
			t.Fatalf("UpdateUserPoints(%d) error = %v", points, err)
		}
	}

	for _, tc := range []struct {
		id   primitive.ObjectID
		want int
	}{
		{user.ID, 157},
		{other.ID, 100},
	} {
		var got models.User
		if err := users.FindOne(ctx, bson.M{"_id": tc.id}).Decode(&got); err != nil {
			t.Fatalf("load user: %v", err)
		}
		if got.Score != tc.want {
			t.Errorf("score for %s = %d, want %d", got.Email, got.Score, tc.want)
		}
	}
}
