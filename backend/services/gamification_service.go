package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"arguehub/db"
	"arguehub/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	gamificationBroadcasterMu sync.RWMutex
	gamificationBroadcaster   func(models.GamificationEvent)
)

// RegisterGamificationBroadcaster sets the callback used to push gamification events over WebSocket.
func RegisterGamificationBroadcaster(fn func(models.GamificationEvent)) {
	gamificationBroadcasterMu.Lock()
	defer gamificationBroadcasterMu.Unlock()
	gamificationBroadcaster = fn
}

func broadcastGamificationEvent(event models.GamificationEvent) {
	gamificationBroadcasterMu.RLock()
	fn := gamificationBroadcaster
	gamificationBroadcasterMu.RUnlock()
	if fn != nil {
		fn(event)
	}
}

// DebateScoreReward returns the score points and action name for a debate result.
func DebateScoreReward(resultStatus string) (int, string) {
	switch resultStatus {
	case "win":
		return 50, "debate_win"
	case "loss":
		return 10, "debate_loss"
	case "draw":
		return 25, "debate_complete"
	default:
		return 10, "debate_complete"
	}
}

// ComputeNextStreak calculates the updated daily streak using UTC calendar days.
func ComputeNextStreak(lastActivity, now time.Time, currentStreak int) int {
	if lastActivity.IsZero() {
		return 1
	}
	lastDay := lastActivity.UTC().Truncate(24 * time.Hour)
	today := now.UTC().Truncate(24 * time.Hour)
	daysApart := int(today.Sub(lastDay).Hours() / 24)

	switch daysApart {
	case 0:
		if currentStreak < 1 {
			return 1
		}
		return currentStreak
	case 1:
		if currentStreak < 0 {
			return 1
		}
		return currentStreak + 1
	default:
		return 1
	}
}

// UpdateStreakAndActivity persists the user's daily streak and last activity timestamp,
// updating the in-memory user only after the database write succeeds.
func UpdateStreakAndActivity(ctx context.Context, userID primitive.ObjectID, user *models.User) error {
	now := time.Now().UTC()
	newStreak := ComputeNextStreak(user.LastActivityDate, now, user.CurrentStreak)

	res, err := db.MongoDatabase.Collection("users").UpdateOne(
		ctx,
		bson.M{"_id": userID},
		bson.M{"$set": bson.M{"currentStreak": newStreak, "lastActivityDate": now}},
	)
	if err != nil {
		return fmt.Errorf("failed to persist streak/activity: %w", err)
	}
	if res.MatchedCount == 0 {
		return fmt.Errorf("failed to persist streak/activity: user %s not found", userID.Hex())
	}

	user.CurrentStreak = newStreak
	user.LastActivityDate = now
	return nil
}

// AwardBadgeIfMissing grants a badge atomically if the user does not already hold it.
func AwardBadgeIfMissing(ctx context.Context, userID primitive.ObjectID, badgeName string, metadata map[string]interface{}) (bool, error) {
	userCollection := db.MongoDatabase.Collection("users")
	res, err := userCollection.UpdateOne(
		ctx,
		bson.M{"_id": userID, "badges": bson.M{"$ne": badgeName}},
		bson.M{"$addToSet": bson.M{"badges": badgeName}},
	)
	if err != nil {
		return false, fmt.Errorf("failed to award badge %s: %w", badgeName, err)
	}
	if res.ModifiedCount == 0 {
		return false, nil
	}

	now := time.Now()
	userBadge := models.UserBadge{
		ID:        primitive.NewObjectID(),
		UserID:    userID,
		BadgeName: badgeName,
		EarnedAt:  now,
		Metadata:  metadata,
	}
	if _, err := db.MongoDatabase.Collection("user_badges").InsertOne(ctx, userBadge); err != nil {
		log.Printf("Error saving badge record %s for user %s: %v", badgeName, userID.Hex(), err)
	}

	broadcastGamificationEvent(models.GamificationEvent{
		Type:      "badge_awarded",
		UserID:    userID.Hex(),
		BadgeName: badgeName,
		Timestamp: now,
	})
	return true, nil
}

// CheckAndAwardAutomaticBadges evaluates score and streak milestones for automatic badges.
func CheckAndAwardAutomaticBadges(ctx context.Context, userID primitive.ObjectID, user models.User, metadata map[string]interface{}) {
	hasBadge := make(map[string]bool, len(user.Badges))
	for _, badge := range user.Badges {
		hasBadge[badge] = true
	}

	milestones := []struct {
		name      string
		qualified bool
	}{
		{name: "Novice", qualified: user.Score >= 10},
		{name: "Streak5", qualified: user.CurrentStreak >= 5},
		{name: "FactMaster", qualified: user.Score >= 500},
	}

	for _, milestone := range milestones {
		if !milestone.qualified || hasBadge[milestone.name] {
			continue
		}
		if _, err := AwardBadgeIfMissing(ctx, userID, milestone.name, metadata); err != nil {
			log.Printf("Error awarding automatic badge %s to user %s: %v", milestone.name, userID.Hex(), err)
		}
	}
}

// UpdateDebateGamification awards score points, updates streak and activity,
// evaluates badges, and broadcasts gamification events for a completed debate.
func UpdateDebateGamification(ctx context.Context, userID primitive.ObjectID, resultStatus, debateType, topic string) error {
	if db.MongoDatabase == nil {
		return errors.New("database is not initialized")
	}

	pointsToAdd, action := DebateScoreReward(resultStatus)
	now := time.Now()

	userCollection := db.MongoDatabase.Collection("users")
	var updatedUser models.User
	err := userCollection.FindOneAndUpdate(
		ctx,
		bson.M{"_id": userID},
		bson.M{
			"$inc": bson.M{"score": pointsToAdd},
			"$set": bson.M{"updatedAt": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updatedUser)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return fmt.Errorf("user not found for gamification update: %s", userID.Hex())
		}
		return fmt.Errorf("failed to update user score: %w", err)
	}

	metadata := map[string]interface{}{
		"debateType": debateType,
		"topic":      topic,
		"result":     resultStatus,
	}
	scoreUpdate := models.ScoreUpdate{
		ID:        primitive.NewObjectID(),
		UserID:    userID,
		Points:    pointsToAdd,
		Action:    action,
		CreatedAt: now,
		Metadata:  metadata,
	}
	if _, err := db.MongoDatabase.Collection("score_updates").InsertOne(ctx, scoreUpdate); err != nil {
		log.Printf("Error saving score update record for user %s: %v", userID.Hex(), err)
	}

	if err := UpdateStreakAndActivity(ctx, userID, &updatedUser); err != nil {
		return err
	}

	badgeMeta := map[string]interface{}{
		"debateType": debateType,
		"topic":      topic,
	}
	if resultStatus == "win" {
		hasFirstWin := false
		for _, badge := range updatedUser.Badges {
			if badge == "FirstWin" {
				hasFirstWin = true
				break
			}
		}
		if !hasFirstWin {
			awarded, err := AwardBadgeIfMissing(ctx, userID, "FirstWin", badgeMeta)
			if err != nil {
				log.Printf("Error awarding FirstWin badge to user %s: %v", userID.Hex(), err)
			} else if awarded {
				updatedUser.Badges = append(updatedUser.Badges, "FirstWin")
			}
		}
	}

	CheckAndAwardAutomaticBadges(ctx, userID, updatedUser, badgeMeta)

	broadcastGamificationEvent(models.GamificationEvent{
		Type:      "score_updated",
		UserID:    userID.Hex(),
		Points:    pointsToAdd,
		NewScore:  updatedUser.Score,
		Action:    action,
		Timestamp: time.Now(),
	})

	return nil
}
