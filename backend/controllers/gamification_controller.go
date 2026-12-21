package controllers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"arguehub/db"
	"arguehub/middlewares"
	"arguehub/models"
	"arguehub/services"
	"arguehub/websocket"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// AwardBadgeRequest represents the request to award a badge
type AwardBadgeRequest struct {
	BadgeName string                 `json:"badgeName" binding:"required"`
	UserID    string                 `json:"userId,omitempty"` // Optional, defaults to current user
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// UpdateScoreRequest represents the request to update a user's score
type UpdateScoreRequest struct {
	UserID   string                 `json:"userId,omitempty"`
	Points   int                    `json:"points" binding:"required"`
	Action   string                 `json:"action" binding:"required"` // "debate_complete", "win", "streak", etc.
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// Valid actions for score updates
var validActions = map[string]bool{
	"debate_complete": true,
	"debate_win":      true,
	"debate_loss":     true,
	"streak":          true,
	"first_debate":    true,
	"participation":   true,
}

// Rate limit configuration: max requests per minute per action
const rateLimitWindow = 1 * time.Minute
const maxRequestsPerWindow = 10

var rateLimitIndexState = struct {
	mu      sync.Mutex
	ensured map[*mongo.Database]bool
}{ensured: make(map[*mongo.Database]bool)}

func isAdminSession(c *gin.Context) bool {
	if c.GetBool("isAdmin") {
		return true
	}
	role := strings.TrimSpace(c.GetString("adminRole"))
	return strings.EqualFold(role, "admin")
}

// AwardBadge awards a badge to a user (admin-only).
func AwardBadge(c *gin.Context) {
	if !isAdminSession(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can award badges"})
		return
	}

	var req AwardBadgeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body", "details": err.Error()})
		return
	}

	var targetUserID primitive.ObjectID
	if strings.TrimSpace(req.UserID) != "" {
		var err error
		targetUserID, err = primitive.ObjectIDFromHex(strings.TrimSpace(req.UserID))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
			return
		}
	} else if userID, exists := c.Get("userID"); exists {
		if uid, ok := userID.(primitive.ObjectID); ok {
			targetUserID = uid
		}
	}
	if targetUserID.IsZero() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Target userId is required"})
		return
	}

	// Validate badge name
	validBadges := map[string]bool{
		"Novice":     true,
		"Streak5":    true,
		"FactMaster": true,
		"FirstWin":   true,
		"Debater10":  true,
	}

	if !validBadges[req.BadgeName] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid badge name"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Check if user exists
	userCollection := db.MongoDatabase.Collection("users")
	var user models.User
	err := userCollection.FindOne(ctx, bson.M{"_id": targetUserID}).Decode(&user)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Add badge atomically to prevent duplicate badge entries under concurrency
	update := bson.M{
		"$addToSet": bson.M{"badges": req.BadgeName},
		"$set":      bson.M{"updatedAt": time.Now()},
	}

	res, err := userCollection.UpdateOne(
		ctx,
		bson.M{"_id": targetUserID, "badges": bson.M{"$ne": req.BadgeName}},
		update,
	)
	if err != nil {
		log.Printf("Error awarding badge: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to award badge"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "User already has this badge"})
		return
	}

	// Save badge record
	badgeCollection := db.MongoDatabase.Collection("user_badges")
	userBadge := models.UserBadge{
		ID:        primitive.NewObjectID(),
		UserID:    targetUserID,
		BadgeName: req.BadgeName,
		EarnedAt:  time.Now(),
		Metadata:  req.Metadata,
	}
	_, err = badgeCollection.InsertOne(ctx, userBadge)
	if err != nil {
		log.Printf("Error saving badge record: %v", err)
		// Don't fail the request, badge was already awarded
	}

	if _, hasAdmin := c.Get("adminID"); hasAdmin {
		_ = middlewares.LogAdminAction(c, "award_badge", "user", targetUserID, map[string]interface{}{
			"badgeName": req.BadgeName,
		})
	}

	// Create notification for the badge
	go func() {
		services.CreateNotification(
			targetUserID,
			models.NotificationTypeBadge,
			"New Badge Earned!",
			fmt.Sprintf("You have earned the %s badge!", req.BadgeName),
			"/profile",
		)
	}()

	// Broadcast badge award via WebSocket
	websocket.BroadcastGamificationEvent(models.GamificationEvent{
		Type:      "badge_awarded",
		UserID:    targetUserID.Hex(),
		BadgeName: req.BadgeName,
		Timestamp: time.Now(),
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "Badge awarded successfully",
		"badge":   req.BadgeName,
		"userId":  targetUserID.Hex(),
	})
}

// UpdateScore updates a user's score (admin-only; regular users earn points
// strictly through server-verified debate/coach completion).
func UpdateScore(c *gin.Context) {
	if !isAdminSession(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Direct client score updates are disabled"})
		return
	}

	var req UpdateScoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body", "details": err.Error()})
		return
	}

	// Validate action
	if !validActions[req.Action] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid action"})
		return
	}

	var targetUserID primitive.ObjectID
	if strings.TrimSpace(req.UserID) != "" {
		var err error
		targetUserID, err = primitive.ObjectIDFromHex(strings.TrimSpace(req.UserID))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
			return
		}
	} else if userID, exists := c.Get("userID"); exists {
		if uid, ok := userID.(primitive.ObjectID); ok {
			targetUserID = uid
		}
	}
	if targetUserID.IsZero() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Target userId is required"})
		return
	}

	// Atomic rate limiting check
	if !checkRateLimit(targetUserID, req.Action) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Rate limit exceeded. Please try again later."})
		return
	}

	// Validate points (anti-cheat: reasonable limits)
	if req.Points < 0 || req.Points > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid points value"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	userCollection := db.MongoDatabase.Collection("users")

	// Update user score atomically
	update := bson.M{
		"$inc": bson.M{"score": req.Points},
		"$set": bson.M{"updatedAt": time.Now()},
	}

	result := userCollection.FindOneAndUpdate(
		ctx,
		bson.M{"_id": targetUserID},
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	)

	var updatedUser models.User
	if err := result.Decode(&updatedUser); err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
			return
		}
		log.Printf("Error updating score: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update score"})
		return
	}

	// Save score update record
	scoreCollection := db.MongoDatabase.Collection("score_updates")
	scoreUpdate := models.ScoreUpdate{
		ID:        primitive.NewObjectID(),
		UserID:    targetUserID,
		Points:    req.Points,
		Action:    req.Action,
		CreatedAt: time.Now(),
		Metadata:  req.Metadata,
	}
	_, err := scoreCollection.InsertOne(ctx, scoreUpdate)
	if err != nil {
		log.Printf("Error saving score update record: %v", err)
		// Don't fail the request
	}

	// Check for automatic badge awards
	checkAndAwardBadges(ctx, targetUserID, updatedUser)

	// Broadcast score update via WebSocket
	websocket.BroadcastGamificationEvent(models.GamificationEvent{
		Type:      "score_updated",
		UserID:    targetUserID.Hex(),
		Points:    req.Points,
		NewScore:  updatedUser.Score,
		Action:    req.Action,
		Timestamp: time.Now(),
	})

	c.JSON(http.StatusOK, gin.H{
		"message":  "Score updated successfully",
		"points":   req.Points,
		"newScore": updatedUser.Score,
	})
}

func ensureRateLimitIndexesForDB(ctx context.Context, database *mongo.Database) error {
	rateLimitIndexState.mu.Lock()
	alreadyEnsured := rateLimitIndexState.ensured[database]
	rateLimitIndexState.mu.Unlock()
	if alreadyEnsured {
		return nil
	}

	if err := db.EnsureRateLimitIndexes(ctx, database); err != nil {
		return err
	}

	rateLimitIndexState.mu.Lock()
	rateLimitIndexState.ensured[database] = true
	rateLimitIndexState.mu.Unlock()
	return nil
}

// checkRateLimit atomically increments the fixed-window counter for (userID, action)
// and returns true only if the resulting count does not exceed maxRequestsPerWindow.
func checkRateLimit(userID primitive.ObjectID, action string) bool {
	if db.MongoDatabase == nil {
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := ensureRateLimitIndexesForDB(ctx, db.MongoDatabase); err != nil {
		log.Printf("Rate limit index initialization failed: %v", err)
		return false
	}

	rateLimitCollection := db.MongoDatabase.Collection("rate_limits")
	windowStart := time.Now().UTC().Truncate(rateLimitWindow)

	filter := bson.M{
		"userId":      userID,
		"action":      action,
		"windowStart": windowStart,
	}
	update := bson.M{
		"$inc": bson.M{"count": 1},
	}
	opts := options.FindOneAndUpdate().
		SetUpsert(true).
		SetReturnDocument(options.After)

	var entry models.RateLimitEntry
	err := rateLimitCollection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&entry)
	if err != nil && mongo.IsDuplicateKeyError(err) {
		// Retry once if a concurrent goroutine created the window document first.
		err = rateLimitCollection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&entry)
	}
	if err != nil {
		log.Printf("Rate limit check failed for user=%s action=%s: %v", userID.Hex(), action, err)
		return false
	}

	return entry.Count <= maxRequestsPerWindow
}

// checkAndAwardBadges checks if user qualifies for automatic badges
func checkAndAwardBadges(ctx context.Context, userID primitive.ObjectID, user models.User) {
	userCollection := db.MongoDatabase.Collection("users")
	hasBadge := make(map[string]bool)
	for _, badge := range user.Badges {
		hasBadge[badge] = true
	}

	awardIfEarned := func(badgeName string) {
		res, err := userCollection.UpdateOne(
			ctx,
			bson.M{"_id": userID, "badges": bson.M{"$ne": badgeName}},
			bson.M{"$addToSet": bson.M{"badges": badgeName}},
		)
		if err != nil || res.ModifiedCount == 0 {
			return
		}
		websocket.BroadcastGamificationEvent(models.GamificationEvent{
			Type:      "badge_awarded",
			UserID:    userID.Hex(),
			BadgeName: badgeName,
			Timestamp: time.Now(),
		})
	}

	// Check for Novice badge (first debate completed)
	if user.Score >= 10 && !hasBadge["Novice"] {
		awardIfEarned("Novice")
	}

	// Check for Streak5 badge (5 day streak)
	if user.CurrentStreak >= 5 && !hasBadge["Streak5"] {
		awardIfEarned("Streak5")
	}

	// Check for FactMaster badge (high score threshold, example: 500 points)
	if user.Score >= 500 && !hasBadge["FactMaster"] {
		awardIfEarned("FactMaster")
	}
}

// GetLeaderboard returns the top users based on their scores
func GetGamificationLeaderboard(c *gin.Context) {
	// Check for authenticated user
	currentemail, exists := c.Get("email")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	// Get limit from query params (default 50)
	limit := 50
	if limitStr := c.Query("limit"); limitStr != "" {
		if parsed, err := parseInt(limitStr); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Query users sorted by Score (descending)
	collection := db.MongoDatabase.Collection("users")
	findOptions := options.Find().SetSort(bson.D{{Key : "score", Value : -1}}).SetLimit(int64(limit))
	cursor, err := collection.Find(ctx, bson.M{}, findOptions)
	if err != nil {
		log.Printf("Failed to fetch users: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch leaderboard data"})
		return
	}
	defer cursor.Close(ctx)

	// Decode users into slice
	var users []models.User
	if err := cursor.All(ctx, &users); err != nil {
		log.Printf("Failed to decode users: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode leaderboard data"})
		return
	}

	// Build debaters list
	var debaters []Debater
	for i, user := range users {
		name := user.DisplayName
		if name == "" {
			name = user.Email // Fallback to email
		}

		avatarURL := user.AvatarURL
		if avatarURL == "" {
			avatarURL = "https://api.dicebear.com/9.x/adventurer/svg?seed=" + name
		}

		isCurrentUser := user.Email == currentemail
		debaters = append(debaters, Debater{
			ID:          user.ID.Hex(),
			Rank:        i + 1,
			Name:        name,
			Score:       user.Score,
			Rating:      int(user.Rating),
			AvatarURL:   avatarURL,
			CurrentUser: isCurrentUser,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"debaters": debaters,
		"total":    len(debaters),
	})
}

// Helper function to parse int
func parseInt(s string) (int, error) {
	var result int
	_, err := fmt.Sscanf(s, "%d", &result)
	return result, err
}
