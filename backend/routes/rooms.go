package routes

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"net/http"
	"strconv"
	"time"

	"arguehub/db"
	"arguehub/services"
	debatews "arguehub/websocket"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Room represents a debate room.
type Room struct {
	ID           string        `json:"id" bson:"_id"`
	Type         string        `json:"type" bson:"type"`
	OwnerID      string        `json:"ownerId" bson:"ownerId"`
	Participants []Participant `json:"participants" bson:"participants"`
	Unfinished   bool          `json:"-" bson:"unfinished"`
}

// Participant represents a user in a room.
type Participant struct {
	ID        string `json:"id" bson:"id"`
	Username  string `json:"username" bson:"username"`
	Elo       int    `json:"elo" bson:"elo"`
	AvatarURL string `json:"avatarUrl" bson:"avatarUrl,omitempty"`
	Email     string `json:"email" bson:"email,omitempty"`
}

// generateRoomID creates a random six-digit room ID as a string.
func generateRoomID() string {
	rand.Seed(time.Now().UnixNano())
	return strconv.Itoa(rand.Intn(900000) + 100000)
}

func userHasUnfinishedRoom(ctx context.Context, userID, exceptRoomID string) (bool, error) {
	filter := bson.M{
		"participants.id": userID,
		"unfinished":      bson.M{"$in": bson.A{true, nil}},
	}
	if exceptRoomID != "" {
		filter["_id"] = bson.M{"$ne": exceptRoomID}
	}
	count, err := db.MongoDatabase.Collection("rooms").CountDocuments(ctx, filter)
	return count > 0, err
}

func authenticatedUserID(c *gin.Context) (string, bool) {
	value, exists := c.Get("userID")
	if !exists {
		return "", false
	}
	userID, ok := value.(primitive.ObjectID)
	if !ok {
		return "", false
	}
	return userID.Hex(), true
}

// CreateRoomHandler handles POST /rooms and creates a new debate room.
// CreateRoomHandler handles POST /rooms and creates a new debate room.
func CreateRoomHandler(c *gin.Context) {
	type CreateRoomInput struct {
		Type string `json:"type"` // public, private, invite
	}

	var input CreateRoomInput
	if err := c.ShouldBindJSON(&input); err != nil || input.Type == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	switch input.Type {
	case "public", "private", "invite":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid room type"})
		return
	}

	// Get user email from middleware-set context
	email, exists := c.Get("email")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized: user email not found"})
		return
	}

	// Query user document using email
	userCollection := db.MongoDatabase.Collection("users")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	emailStr, ok := email.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid email format"})
		return
	}

	var user struct {
		ID          primitive.ObjectID `bson:"_id"`
		Email       string             `bson:"email"`
		DisplayName string             `bson:"displayName"`
		Rating      float64            `bson:"rating"`
		AvatarURL   string             `bson:"avatarUrl"`
	}

	err := userCollection.FindOne(ctx, bson.M{"email": emailStr}).Decode(&user)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Add the room creator as the first participant
	creatorParticipant := Participant{
		ID:        user.ID.Hex(),
		Username:  user.DisplayName,
		Elo:       int(math.Round(user.Rating)),
		AvatarURL: user.AvatarURL,
		Email:     user.Email,
	}

	roomID := generateRoomID()
	hasUnfinishedRoom, err := userHasUnfinishedRoom(ctx, creatorParticipant.ID, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check existing debates"})
		return
	}
	if hasUnfinishedRoom {
		c.JSON(http.StatusConflict, gin.H{"error": "User already has an unfinished online debate"})
		return
	}

	newRoom := Room{
		ID:           roomID,
		Type:         input.Type,
		OwnerID:      creatorParticipant.ID,
		Participants: []Participant{creatorParticipant},
		Unfinished:   true,
	}

	roomCollection := db.MongoDatabase.Collection("rooms")
	_, err = roomCollection.InsertOne(ctx, newRoom)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "User already has an unfinished online debate"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create room"})
		return
	}

	c.JSON(http.StatusOK, newRoom)
}

// GetRoomsHandler handles GET /rooms and returns all rooms.
func GetRoomsHandler(c *gin.Context) {

	collection := db.MongoDatabase.Collection("rooms")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cursor, err := collection.Find(ctx, bson.D{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error fetching rooms"})
		return
	}

	var rooms []Room
	if err = cursor.All(ctx, &rooms); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error decoding rooms"})
		return
	}

	c.JSON(http.StatusOK, rooms)
}

// GetMyActiveRoomHandler returns the authenticated user's unfinished room.
func GetMyActiveRoomHandler(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	var room struct {
		ID      string `bson:"_id"`
		OwnerID string `bson:"ownerId"`
	}
	err := db.MongoDatabase.Collection("rooms").FindOne(ctx, bson.M{
		"participants.id": userID,
		"unfinished":      bson.M{"$in": bson.A{true, nil}},
	}, options.FindOne().SetProjection(bson.M{"_id": 1, "ownerId": 1})).Decode(&room)
	if errors.Is(err, mongo.ErrNoDocuments) {
		c.JSON(http.StatusNotFound, gin.H{"error": "No unfinished room found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to find unfinished room"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":       room.ID,
		"canClose": room.OwnerID == userID,
	})
}

// CloseRoomHandler lets the room creator explicitly finish an unfinished room.
func CloseRoomHandler(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	roomID := c.Param("id")
	var room struct {
		OwnerID string `bson:"ownerId"`
	}
	err := db.MongoDatabase.Collection("rooms").FindOne(ctx, bson.M{"_id": roomID}).Decode(&room)
	if errors.Is(err, mongo.ErrNoDocuments) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Room not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to find room"})
		return
	}
	if room.OwnerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the room creator can close it"})
		return
	}

	if err := debatews.CloseRoom(roomID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to close room"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": roomID, "message": "Room closed"})
}

// JoinRoomHandler handles POST /rooms/:id/join where a user joins a room.
func JoinRoomHandler(c *gin.Context) {
	roomId := c.Param("id")

	// Get user email from middleware-set context
	email, exists := c.Get("email")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized: user email not found"})
		return
	}

	// Query user document using email
	userCollection := db.MongoDatabase.Collection("users")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	emailStr, ok := email.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid email format"})
		return
	}

	var user struct {
		ID          primitive.ObjectID `bson:"_id"`
		Email       string             `bson:"email"`
		DisplayName string             `bson:"displayName"`
		Rating      float64            `bson:"rating"`
		AvatarURL   string             `bson:"avatarUrl"`
	}

	err := userCollection.FindOne(ctx, bson.M{"email": emailStr}).Decode(&user)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Create participant
	participant := Participant{
		ID:        user.ID.Hex(),
		Username:  user.DisplayName,
		Elo:       int(math.Round(user.Rating)),
		AvatarURL: user.AvatarURL,
		Email:     user.Email,
	}

	hasUnfinishedRoom, err := userHasUnfinishedRoom(ctx, participant.ID, roomId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check existing debates"})
		return
	}
	if hasUnfinishedRoom {
		c.JSON(http.StatusConflict, gin.H{"error": "User already has an unfinished online debate"})
		return
	}

	// Use atomic operation to join room
	roomCollection := db.MongoDatabase.Collection("rooms")
	filter := bson.M{
		"_id":        roomId,
		"unfinished": bson.M{"$in": bson.A{true, nil}},
	}
	update := mongo.Pipeline{
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "participants", Value: bson.D{{Key: "$cond", Value: bson.A{
				bson.D{{Key: "$in", Value: bson.A{participant.ID, "$participants.id"}}},
				bson.D{{Key: "$map", Value: bson.D{
					{Key: "input", Value: "$participants"},
					{Key: "as", Value: "existingParticipant"},
					{Key: "in", Value: bson.D{{Key: "$cond", Value: bson.A{
						bson.D{{Key: "$eq", Value: bson.A{"$$existingParticipant.id", participant.ID}}},
						bson.D{{Key: "$literal", Value: participant}},
						"$$existingParticipant",
					}}}},
					{Key: "unfinished", Value: true},
				}}},
				bson.D{{Key: "$concatArrays", Value: bson.A{
					"$participants",
					bson.A{bson.D{{Key: "$literal", Value: participant}}},
				}}},
			}}}},
		}}},
	}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var updatedRoom Room
	if err := roomCollection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updatedRoom); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "User already has an unfinished online debate"})
			return
		}
		if errors.Is(err, mongo.ErrNoDocuments) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Room not found or already finished"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not join room"})
		return
	}

	// Remove user from matchmaking pool if they were in it
	matchmakingService := services.GetMatchmakingService()
	matchmakingService.RemoveFromPool(user.ID.Hex())

	c.JSON(http.StatusOK, updatedRoom)
}

// GetRoomParticipantsHandler handles GET /rooms/:id/participants and returns the participants of a room.
func GetRoomParticipantsHandler(c *gin.Context) {
	roomId := c.Param("id")

	// Get user email from middleware-set context
	email, exists := c.Get("email")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized: user email not found"})
		return
	}

	// Query room document
	roomCollection := db.MongoDatabase.Collection("rooms")
	userCollection := db.MongoDatabase.Collection("users")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var room Room
	err := roomCollection.FindOne(ctx, bson.M{"_id": roomId}).Decode(&room)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Room not found"})
		return
	}

	// Get user ID from email
	emailStr, ok := email.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid email format"})
		return
	}

	var user struct {
		ID primitive.ObjectID `bson:"_id"`
	}
	err = userCollection.FindOne(ctx, bson.M{"email": emailStr}).Decode(&user)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Check if user is a participant in this room
	isParticipant := false
	for _, participant := range room.Participants {
		if participant.ID == user.ID.Hex() {
			isParticipant = true
			break
		}
	}

	if !isParticipant {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not a participant in this room"})
		return
	}

	// Prepare email list for batch lookup
	emailSet := make(map[string]struct{})
	for _, participant := range room.Participants {
		if participant.Email != "" {
			emailSet[participant.Email] = struct{}{}
		}
	}

	emailList := make([]string, 0, len(emailSet))
	for addr := range emailSet {
		emailList = append(emailList, addr)
	}

	type userDetails struct {
		Email       string  `bson:"email"`
		DisplayName string  `bson:"displayName"`
		Rating      float64 `bson:"rating"`
		AvatarURL   string  `bson:"avatarUrl"`
	}
	userMap := make(map[string]userDetails, len(emailList))

	if len(emailList) > 0 {
		cursor, err := userCollection.Find(ctx, bson.M{"email": bson.M{"$in": emailList}})
		if err == nil {
			var users []userDetails
			if err := cursor.All(ctx, &users); err == nil {
				for _, u := range users {
					userMap[u.Email] = u
				}
			}
		}
	}

	// Get full user details for each participant
	var participantsWithDetails []gin.H

	for _, participant := range room.Participants {
		avatarURL := participant.AvatarURL
		if avatarURL == "" {
			avatarURL = "https://api.dicebear.com/9.x/adventurer/svg?seed=" + participant.ID
		}

		displayName := participant.Username
		elo := participant.Elo

		if participant.Email != "" {
			if details, found := userMap[participant.Email]; found {
				if details.DisplayName != "" {
					displayName = details.DisplayName
				}
				if details.AvatarURL != "" {
					avatarURL = details.AvatarURL
				}
				if details.Rating != 0 {
					elo = int(math.Round(details.Rating))
				}
			}
		}

		participantsWithDetails = append(participantsWithDetails, gin.H{
			"id":          participant.ID,
			"username":    displayName,
			"displayName": displayName,
			"elo":         elo,
			"avatarUrl":   avatarURL,
		})
	}

	ownerID := room.OwnerID
	if ownerID == "" && len(room.Participants) > 0 {
		ownerID = room.Participants[0].ID
	}

	c.JSON(http.StatusOK, gin.H{
		"ownerId":      ownerID,
		"participants": participantsWithDetails,
	})
}
