package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"arguehub/db"
	"arguehub/services"
	"arguehub/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

var upgrader = websocket.Upgrader{
	// In production, adjust the CheckOrigin function to allow only trusted origins.
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// Room represents a debate room with connected clients.
type Room struct {
	Clients      map[*websocket.Conn]*Client
	OwnerID      string
	Phase        string
	Topic        string
	DebaterRoles map[string]string
	Mutex        sync.Mutex
}

const (
	setupPhase    = "setup"
	finishedPhase = "finished"
	concededPhase = "conceded"
)

var debatePhaseOrder = []string{
	"openingFor",
	"openingAgainst",
	"crossForQuestion",
	"crossAgainstAnswer",
	"crossAgainstQuestion",
	"crossForAnswer",
	"closingFor",
	"closingAgainst",
	"finished",
}

func nextDebatePhase(currentPhase string) (string, bool) {
	if currentPhase == "" || currentPhase == setupPhase {
		return debatePhaseOrder[0], true
	}

	for index, phase := range debatePhaseOrder {
		if phase == currentPhase && index+1 < len(debatePhaseOrder) {
			return debatePhaseOrder[index+1], true
		}
	}

	return "", false
}

func debatePhaseRole(phase string) string {
	switch phase {
	case "openingFor", "crossForQuestion", "crossForAnswer", "closingFor":
		return "for"
	case "openingAgainst", "crossAgainstQuestion", "crossAgainstAnswer", "closingAgainst":
		return "against"
	default:
		return ""
	}
}

// debateStartErrorLocked validates the setup state. The caller must hold room.Mutex.
func debateStartErrorLocked(room *Room) error {
	debaters := 0
	roles := map[string]bool{}
	for _, client := range room.Clients {
		if client.IsSpectator {
			continue
		}

		debaters++
		if client.Role != "for" && client.Role != "against" {
			return errors.New("both debaters must select a stance")
		}
		if roles[client.Role] {
			return errors.New("each debater must choose a different stance")
		}
		roles[client.Role] = true
		if !client.Ready {
			return errors.New("both debaters must be ready")
		}
	}

	if debaters != 2 {
		return errors.New("two debaters must be connected")
	}
	if !roles["for"] || !roles["against"] {
		return errors.New("one debater must choose For and the other Against")
	}
	return nil
}

// Client represents a connected client with user information
type Client struct {
	Conn         *websocket.Conn
	writeMu      sync.Mutex // Mutex for safe WebSocket writes
	UserID       string
	Username     string
	Email        string
	AvatarURL    string
	Elo          int
	IsSpectator  bool
	IsTyping     bool
	IsSpeaking   bool
	PartialText  string
	LastActivity time.Time
	IsMuted      bool   // New field to track mute status
	Role         string // New field to track debate role (for/against)
	Ready        bool   // Whether the debater is ready to start
	SpeechText   string // New field to store speech text
	ConnectionID string
}

// SafeWriteJSON safely writes JSON data to the client's WebSocket connection
func (c *Client) SafeWriteJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.Conn.WriteJSON(v)
}

// SafeWriteMessage safely writes raw WebSocket messages to the client's connection
func (c *Client) SafeWriteMessage(messageType int, data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.Conn.WriteMessage(messageType, data)
}

type Message struct {
	Type     string          `json:"type"`
	Room     string          `json:"room,omitempty"`
	Username string          `json:"username,omitempty"`
	UserID   string          `json:"userId,omitempty"`
	Content  string          `json:"content,omitempty"`
	Extra    json.RawMessage `json:"extra,omitempty"`
	// New fields for real-time communication
	IsTyping    bool   `json:"isTyping,omitempty"`
	IsSpeaking  bool   `json:"isSpeaking,omitempty"`
	PartialText string `json:"partialText,omitempty"`
	Timestamp   int64  `json:"timestamp,omitempty"`
	Mode        string `json:"mode,omitempty"` // 'type' or 'speak'
	// Debate-specific fields
	Phase string `json:"phase,omitempty"`
	Topic string `json:"topic,omitempty"`
	Role  string `json:"role,omitempty"`
	Ready *bool  `json:"ready,omitempty"`
	// New fields for automatic muting
	IsMuted        bool   `json:"isMuted,omitempty"`
	CurrentTurn    string `json:"currentTurn,omitempty"`    // "for" or "against"
	SpeechText     string `json:"speechText,omitempty"`     // Converted speech to text
	LiveTranscript string `json:"liveTranscript,omitempty"` // Live/interim transcript
}

type TypingIndicator struct {
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	IsTyping    bool   `json:"isTyping"`
	IsSpeaking  bool   `json:"isSpeaking"`
	PartialText string `json:"partialText,omitempty"`
}

var rooms = make(map[string]*Room)
var roomsMutex sync.Mutex

// snapshotRecipients returns a slice of clients to send messages to, excluding the specified connection
func snapshotRecipients(room *Room, exclude *websocket.Conn) []*Client {
	room.Mutex.Lock()
	defer room.Mutex.Unlock()
	out := make([]*Client, 0, len(room.Clients))
	for cc, cl := range room.Clients {
		if cc == exclude {
			continue
		}
		out = append(out, cl)
	}
	return out
}

func nonSpectatorRecipients(room *Room, exclude *websocket.Conn) []*Client {
	room.Mutex.Lock()
	defer room.Mutex.Unlock()
	out := make([]*Client, 0, len(room.Clients))
	for cc, cl := range room.Clients {
		if (exclude != nil && cc == exclude) || cl.IsSpectator {
			continue
		}
		out = append(out, cl)
	}
	return out
}

func countDebaters(room *Room) int {
	room.Mutex.Lock()
	defer room.Mutex.Unlock()
	count := 0
	for _, cl := range room.Clients {
		if !cl.IsSpectator {
			count++
		}
	}
	return count
}

func countSpectators(room *Room) int {
	room.Mutex.Lock()
	defer room.Mutex.Unlock()
	count := 0
	for _, cl := range room.Clients {
		if cl.IsSpectator {
			count++
		}
	}
	return count
}

func buildParticipantsMessage(room *Room) map[string]interface{} {
	room.Mutex.Lock()
	defer room.Mutex.Unlock()

	phase := room.Phase
	if phase == "" {
		phase = setupPhase
	}

	participants := make([]map[string]interface{}, 0, len(room.Clients))
	spectatorCount := 0

	for _, client := range room.Clients {
		if client.IsSpectator {
			spectatorCount++
			continue
		}

		participants = append(participants, map[string]interface{}{
			"id":          client.UserID,
			"displayName": client.Username,
			"email":       client.Email,
			"role":        client.Role,
			"ready":       client.Ready,
			"isMuted":     client.IsMuted,
		})
	}

	message := map[string]interface{}{
		"type":             "roomParticipants",
		"roomParticipants": participants,
		"spectatorCount":   spectatorCount,
		"phase":            phase,
		"topic":            room.Topic,
	}

	return message
}

func broadcastParticipants(room *Room) {
	message := buildParticipantsMessage(room)
	for _, client := range snapshotRecipients(room, nil) {
		if err := client.SafeWriteJSON(message); err != nil {
		}
	}
}

func notifySpectatorStatus(room *Room, spectator *Client, joined bool) {
	if spectator == nil {
		return
	}

	messageType := "spectatorJoined"
	if !joined {
		messageType = "spectatorLeft"
	}

	status := map[string]interface{}{
		"type": messageType,
		"spectator": map[string]interface{}{
			"connectionId":         spectator.ConnectionID,
			"spectatorUserId":      spectator.UserID,
			"spectatorDisplayName": spectator.Username,
		},
		"spectatorCount": countSpectators(room),
	}

	for _, client := range nonSpectatorRecipients(room, nil) {
		if err := client.SafeWriteJSON(status); err != nil {
		}
	}
}

func broadcastRawToDebaters(room *Room, exclude *websocket.Conn, payload []byte) {
	recipients := nonSpectatorRecipients(room, exclude)
	for _, client := range recipients {
		if err := client.SafeWriteMessage(websocket.TextMessage, payload); err != nil {
		}
	}
}

// WebsocketHandler handles WebSocket connections for debate signaling.
func WebsocketHandler(c *gin.Context) {

	authz := c.GetHeader("Authorization")
	token := strings.TrimPrefix(authz, "Bearer ")
	if token == "" {
		token = c.Query("token")
	} else {
	}

	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Missing token"})
		return
	}

	// Validate token
	valid, email, err := utils.ValidateTokenAndFetchEmail("./config/config.prod.yml", token, c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
		return
	}
	if !valid || email == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
		return
	}

	roomID := c.Query("room")
	if roomID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing room parameter"})
		return
	}

	// Get user details from database
	userID, username, avatarURL, rating, err := getUserDetails(email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user details"})
		return
	}

	// Load the room and enforce participant authorization for debaters.
	roomCollection := db.MongoDatabase.Collection("rooms")
	var persistedRoom struct {
		OwnerID      string            `bson:"ownerId"`
		Status       string            `bson:"status"`
		Phase        string            `bson:"phase"`
		Topic        string            `bson:"topic"`
		DebaterRoles map[string]string `bson:"debaterRoles"`
		Participants []struct {
			ID    string `bson:"id"`
			Email string `bson:"email"`
		} `bson:"participants"`
	}
	lookupContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := roomCollection.FindOne(lookupContext, bson.M{"_id": roomID}).Decode(&persistedRoom); err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusNotFound, gin.H{"error": "Room not found"})
		} else {
			log.Printf("[ws] failed to load room owner: room=%s err=%v", roomID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load room"})
		}
		return
	}

	isSpectator := strings.EqualFold(c.Query("spectator"), "true")
	if !isSpectator {
		inPersistedParticipants := false
		for _, p := range persistedRoom.Participants {
			if (p.ID != "" && p.ID == userID) || (p.Email != "" && strings.EqualFold(p.Email, email)) {
				inPersistedParticipants = true
				break
			}
		}
		if _, hasRole := persistedRoom.DebaterRoles[userID]; hasRole {
			inPersistedParticipants = true
		}
		statusLower := strings.ToLower(strings.TrimSpace(persistedRoom.Status))
		if !inPersistedParticipants && (len(persistedRoom.Participants) >= 2 || statusLower == "active" || statusLower == "finished" || statusLower == "conceded") {
			c.JSON(http.StatusForbidden, gin.H{"error": "You are not a participant in this room"})
			return
		}
	}

	ownerID := persistedRoom.OwnerID
	if ownerID == "" && len(persistedRoom.Participants) > 0 {
		ownerID = persistedRoom.Participants[0].ID
	}

	roomsMutex.Lock()
	if _, exists := rooms[roomID]; !exists {
		initialPhase := persistedRoom.Phase
		if initialPhase == "" {
			initialPhase = setupPhase
		}
		roles := make(map[string]string, len(persistedRoom.DebaterRoles))
		for k, v := range persistedRoom.DebaterRoles {
			roles[k] = v
		}
		rooms[roomID] = &Room{
			Clients:      make(map[*websocket.Conn]*Client),
			OwnerID:      ownerID,
			Phase:        initialPhase,
			Topic:        persistedRoom.Topic,
			DebaterRoles: roles,
		}
	}
	room := rooms[roomID]
	roomsMutex.Unlock()

	// Upgrade the connection.
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	// Check if this is a spectator connection (they want to receive video streams)
	// Allow spectators to connect even if room has 2 debaters
	room.Mutex.Lock()
	currentDebaters := 0
	for _, existing := range room.Clients {
		if !existing.IsSpectator {
			currentDebaters++
		}
	}
	maxDebaters := 2
	if !isSpectator && currentDebaters >= maxDebaters {
		room.Mutex.Unlock()
		log.Printf("[ws] rejecting debater %s for room %s: already full", email, roomID)
		conn.Close()
		return
	}
	room.Mutex.Unlock()

	if avatarURL == "" {
		avatarURL = "https://api.dicebear.com/9.x/big-ears/svg?seed=Nolan"
	}
	if rating == 0 {
		rating = 1500
	}

	// Create client instance
	client := &Client{
		Conn:         conn,
		UserID:       userID,
		Username:     username,
		Email:        email,
		AvatarURL:    avatarURL,
		Elo:          rating,
		IsSpectator:  isSpectator,
		IsTyping:     false,
		IsSpeaking:   false,
		PartialText:  "",
		LastActivity: time.Now(),
		IsMuted:      false,
		Role:         "",
		SpeechText:   "",
	}

	if isSpectator {
		client.Role = "spectator"
		client.ConnectionID = uuid.New().String()
	}

	// Mark as spectator if needed (we can add a field to Client struct for this)
	// For now, we'll handle it through the message handlers

	// Send current participants to the new client
	room.Mutex.Lock()
	if !client.IsSpectator && room.Phase != "" && room.Phase != setupPhase {
		if role, assigned := room.DebaterRoles[userID]; assigned {
			client.Role = role
			client.Ready = true
		}
	}
	room.Clients[conn] = client
	room.Mutex.Unlock()

	// Send participants list to newly connected client
	participantsMsg := buildParticipantsMessage(room)
	client.SafeWriteJSON(participantsMsg)

	// Send existing participants' detailed info to the new client
	for connRef, existing := range room.Clients {
		payload := map[string]interface{}{
			"id":          existing.UserID,
			"username":    existing.Username,
			"displayName": existing.Username,
			"email":       existing.Email,
			"avatarUrl":   existing.AvatarURL,
			"elo":         existing.Elo,
		}
		detailMessage := map[string]interface{}{
			"type":        "userDetails",
			"userDetails": payload,
		}

		if connRef == conn {
			// Already sent this client's participant data; ensure they have their own detail payload too
			client.SafeWriteJSON(detailMessage)
		} else {
			// Send existing participant info to the new client
			client.SafeWriteJSON(detailMessage)
		}
	}

	// Prepare detailed payload for the new client to broadcast to others
	userDetailsPayload := map[string]interface{}{
		"id":          client.UserID,
		"username":    client.Username,
		"displayName": client.Username,
		"email":       client.Email,
		"avatarUrl":   client.AvatarURL,
		"elo":         client.Elo,
	}

	userDetailsMessage := map[string]interface{}{
		"type":        "userDetails",
		"userDetails": userDetailsPayload,
	}

	// Broadcast new participant to other clients
	for _, r := range snapshotRecipients(room, conn) {
		r.SafeWriteJSON(userDetailsMessage)
		r.SafeWriteJSON(participantsMsg)
	}

	if client.IsSpectator {
		log.Printf("[ws] spectator connected: room=%s connectionId=%s user=%s", roomID, client.ConnectionID, client.Email)
		notifySpectatorStatus(room, client, true)
	}

	// Listen for messages.
	for {
		messageType, msg, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Printf("[ws] connection closed: room=%s spectator=%t user=%s", roomID, client.IsSpectator, client.Email)
			} else {
				log.Printf("[ws] read error: room=%s spectator=%t user=%s err=%v", roomID, client.IsSpectator, client.Email, err)
			}
			// Remove client from room.
			var (
				disconnectedClient *Client
				exists             bool
				clientCount        int
			)
			room.Mutex.Lock()
			if disconnectedClient, exists = room.Clients[conn]; exists {
				delete(room.Clients, conn)
			}
			clientCount = len(room.Clients)

			// If room is empty, delete it.
			if clientCount == 0 {
				roomsMutex.Lock()
				delete(rooms, roomID)
				roomsMutex.Unlock()
			}
			room.Mutex.Unlock()

			if exists && disconnectedClient.IsSpectator {
				log.Printf("[ws] spectator disconnected: room=%s connectionId=%s user=%s", roomID, disconnectedClient.ConnectionID, disconnectedClient.Email)
				notifySpectatorStatus(room, disconnectedClient, false)
			}

			// Broadcast updated participants to remaining clients
			if clientCount > 0 {
				broadcastParticipants(room)
			}
			break
		}

		// Parse the message
		var message Message
		if err := json.Unmarshal(msg, &message); err != nil {
			continue
		}

		// Update client activity
		room.Mutex.Lock()
		if client, exists := room.Clients[conn]; exists {
			client.LastActivity = time.Now()
		}
		room.Mutex.Unlock()

		// Handle different message types
		switch message.Type {
		case "join":
			// Handle join message - just acknowledge it
		case "message":
			handleChatMessage(room, conn, message, client, roomID)
		case "typing":
			handleTypingIndicator(room, conn, message, client, roomID)
		case "speaking":
			handleSpeakingIndicator(room, conn, message, client, roomID)
		case "speechText":
			handleSpeechText(room, conn, message, client, roomID)
		case "liveTranscript":
			handleLiveTranscript(room, conn, message, client, roomID)
		case "phaseChange":
			handlePhaseChange(room, conn, message, roomID)
		case "topicChange":
			handleTopicChange(room, conn, message, roomID)
		case "roleSelection":
			handleRoleSelection(room, conn, message, roomID)
		case "ready":
			handleReadyStatus(room, conn, message, roomID)
		case "mute":
			handleMuteRequest(room, conn, message, client, roomID)
		case "unmute":
			handleUnmuteRequest(room, conn, message, client, roomID)
		case "concede":
			handleConcede(room, conn, message, client, roomID)
		default:
			if message.Type == "requestOffer" && client.IsSpectator {
				var req map[string]interface{}
				if err := json.Unmarshal(msg, &req); err == nil {
					if client.ConnectionID == "" {
						client.ConnectionID = uuid.New().String()
					}
					log.Printf("[ws] spectator requestOffer: room=%s connectionId=%s user=%s", roomID, client.ConnectionID, client.Email)
					req["connectionId"] = client.ConnectionID
					req["spectatorUserId"] = client.UserID
					req["spectatorDisplayName"] = client.Username
					if enriched, err := json.Marshal(req); err == nil {
						broadcastRawToDebaters(room, conn, enriched)
						continue
					}
				}
			}
			// Broadcast the message to all other clients in the room (including spectators).
			// This handles WebRTC offers, answers, candidates, etc.
			recipientCount := 0
			for _, r := range snapshotRecipients(room, conn) {
				if err := r.SafeWriteMessage(messageType, msg); err != nil {
				} else {
					recipientCount++
				}
			}
		}
	}
}

// handleChatMessage handles chat messages with enhanced features
func handleChatMessage(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	// Add timestamp if not provided
	if message.Timestamp == 0 {
		message.Timestamp = time.Now().Unix()
	}

	// Reset typing/speaking indicators
	room.Mutex.Lock()
	client.IsTyping = false
	client.IsSpeaking = false
	client.PartialText = ""
	room.Mutex.Unlock()

	// Broadcast to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":      "message",
			"userId":    client.UserID,
			"username":  client.Username,
			"content":   message.Content,
			"timestamp": message.Timestamp,
			"mode":      message.Mode,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// handleTypingIndicator handles typing indicators
func handleTypingIndicator(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	room.Mutex.Lock()
	client.IsTyping = message.IsTyping
	client.PartialText = message.PartialText
	room.Mutex.Unlock()

	// Broadcast typing indicator to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":        "typingIndicator",
			"userId":      client.UserID,
			"username":    client.Username,
			"isTyping":    message.IsTyping,
			"partialText": message.PartialText,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// handleSpeakingIndicator handles speaking indicators
func handleSpeakingIndicator(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	room.Mutex.Lock()
	client.IsSpeaking = message.IsSpeaking
	room.Mutex.Unlock()

	// Broadcast speaking indicator to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":       "speakingIndicator",
			"userId":     client.UserID,
			"username":   client.Username,
			"isSpeaking": message.IsSpeaking,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// handleSpeechText handles speech-to-text conversion
func handleSpeechText(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	room.Mutex.Lock()
	client.SpeechText = message.SpeechText
	room.Mutex.Unlock()

	// Broadcast speech text to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":       "speechText",
			"userId":     client.UserID,
			"username":   client.Username,
			"speechText": client.SpeechText,
			"phase":      message.Phase,
			"role":       client.Role,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// handleLiveTranscript handles live/interim transcript updates
func handleLiveTranscript(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	// Broadcast live transcript to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":           "liveTranscript",
			"userId":         client.UserID,
			"username":       client.Username,
			"liveTranscript": message.LiveTranscript,
			"phase":          message.Phase,
			"role":           client.Role,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// handlePhaseChange handles phase changes
func handlePhaseChange(room *Room, conn *websocket.Conn, message Message, roomID string) {
	type muteUpdate struct {
		client   *Client
		response map[string]interface{}
	}

	room.Mutex.Lock()
	sender, exists := room.Clients[conn]
	if !exists || sender.IsSpectator {
		room.Mutex.Unlock()
		return
	}

	currentPhase := room.Phase
	if currentPhase == "" {
		currentPhase = setupPhase
	}
	expectedPhase, hasNextPhase := nextDebatePhase(currentPhase)
	if !hasNextPhase || message.Phase != expectedPhase {
		room.Mutex.Unlock()
		return
	}

	expectedRole := debatePhaseRole(currentPhase)
	if currentPhase == setupPhase {
		expectedRole = "for"
		if err := debateStartErrorLocked(room); err != nil {
			room.Mutex.Unlock()
			_ = sender.SafeWriteJSON(map[string]interface{}{
				"type":   "phaseChangeRejected",
				"reason": err.Error(),
			})
			return
		}
		if sender.Role != expectedRole {
			room.Mutex.Unlock()
			_ = sender.SafeWriteJSON(map[string]interface{}{
				"type":   "phaseChangeRejected",
				"reason": "the For debater starts the debate",
			})
			return
		}
	}
	if expectedRole == "" || sender.Role != expectedRole {
		room.Mutex.Unlock()
		_ = sender.SafeWriteJSON(map[string]interface{}{
			"type":   "phaseChangeRejected",
			"reason": "only the debater whose turn is ending can advance the phase",
		})
		return
	}

	prevPhase := room.Phase
	var prevRoles map[string]string
	if room.DebaterRoles != nil {
		prevRoles = make(map[string]string, len(room.DebaterRoles))
		for uid, role := range room.DebaterRoles {
			prevRoles[uid] = role
		}
	}

	room.Phase = message.Phase
	if currentPhase == setupPhase {
		if room.DebaterRoles == nil {
			room.DebaterRoles = make(map[string]string, 2)
		}
		for _, client := range room.Clients {
			if !client.IsSpectator {
				room.DebaterRoles[client.UserID] = client.Role
			}
		}
	}
	rolesSnapshot := make(map[string]string, len(room.DebaterRoles))
	for uid, role := range room.DebaterRoles {
		rolesSnapshot[uid] = role
	}
	room.Mutex.Unlock()

	// Persist authoritative debate phase/roles before mutating mute states or
	// notifying clients so /submit-transcripts sees the updated state and a DB
	// failure leaves clients in sync.
	now := time.Now()
	stateUpdate := bson.M{
		"phase":     message.Phase,
		"updatedAt": now,
	}
	if currentPhase == setupPhase {
		stateUpdate["status"] = "active"
		stateUpdate["debaterRoles"] = rolesSnapshot
		stateUpdate["startedAt"] = now
	} else if message.Phase == finishedPhase {
		stateUpdate["status"] = finishedPhase
		stateUpdate["debaterRoles"] = rolesSnapshot
		stateUpdate["finishedAt"] = now
	}
	if err := persistRoomState(roomID, stateUpdate); err != nil {
		room.Mutex.Lock()
		if room.Phase == message.Phase {
			room.Phase = prevPhase
			room.DebaterRoles = prevRoles
		}
		room.Mutex.Unlock()
		_ = sender.SafeWriteJSON(map[string]interface{}{
			"type":   "phaseChangeRejected",
			"reason": "failed to persist debate state, please try again",
		})
		return
	}

	room.Mutex.Lock()
	currentTurn := debatePhaseRole(room.Phase)
	muteUpdates := make([]muteUpdate, 0, len(room.Clients))
	for _, client := range room.Clients {
		if client.IsSpectator || (client.Role != "for" && client.Role != "against") {
			continue
		}

		shouldBeMuted := client.Role != currentTurn
		client.IsMuted = shouldBeMuted
		muteUpdates = append(muteUpdates, muteUpdate{
			client: client,
			response: map[string]interface{}{
				"type":        "autoMuteStatus",
				"userId":      client.UserID,
				"username":    client.Username,
				"isMuted":     shouldBeMuted,
				"currentTurn": currentTurn,
				"phase":       room.Phase,
			},
		})
	}
	room.Mutex.Unlock()

	for _, update := range muteUpdates {
		if err := update.client.SafeWriteJSON(update.response); err != nil {
		}
	}

	// Send only the validated phase to all clients so the server remains authoritative.
	phaseMessage := Message{Type: "phaseChange", Phase: message.Phase}
	for _, recipient := range snapshotRecipients(room, nil) {
		if err := recipient.SafeWriteJSON(phaseMessage); err != nil {
		}
	}
}

// handleTopicChange handles topic changes
func handleTopicChange(room *Room, conn *websocket.Conn, message Message, roomID string) {
	room.Mutex.Lock()
	client, exists := room.Clients[conn]
	isOwner := exists && !client.IsSpectator && client.UserID == room.OwnerID
	room.Mutex.Unlock()

	if !isOwner {
		return
	}

	trimmedTopic := strings.TrimSpace(message.Topic)
	if err := persistRoomState(roomID, bson.M{
		"topic":     trimmedTopic,
		"updatedAt": time.Now(),
	}); err != nil {
		return
	}

	room.Mutex.Lock()
	room.Topic = trimmedTopic
	room.Mutex.Unlock()

	// Broadcast topic change to other clients
	for _, r := range snapshotRecipients(room, conn) {
		if err := r.SafeWriteJSON(message); err != nil {
		}
	}
}

// handleRoleSelection handles role selection
func handleRoleSelection(room *Room, conn *websocket.Conn, message Message, roomID string) {
	room.Mutex.Lock()
	client, exists := room.Clients[conn]
	if !exists || client.IsSpectator || (room.Phase != "" && room.Phase != setupPhase) || (message.Role != "for" && message.Role != "against") {
		room.Mutex.Unlock()
		return
	}
	for _, other := range room.Clients {
		if other != client && !other.IsSpectator && other.Role == message.Role {
			room.Mutex.Unlock()
			_ = client.SafeWriteJSON(map[string]interface{}{
				"type":   "roleSelectionRejected",
				"reason": "your opponent already chose that stance",
				"role":   client.Role,
			})
			return
		}
	}
	client.Role = message.Role
	client.Ready = false
	room.Mutex.Unlock()

	// Broadcast role selection to other clients
	for _, r := range snapshotRecipients(room, conn) {
		if err := r.SafeWriteJSON(message); err != nil {
		}
	}

	// Send updated participant snapshot to everyone
	broadcastParticipants(room)
}

// handleReadyStatus handles ready status
func handleReadyStatus(room *Room, conn *websocket.Conn, message Message, roomID string) {
	if message.Ready == nil {
		return
	}

	room.Mutex.Lock()
	client, exists := room.Clients[conn]
	if !exists || client.IsSpectator {
		room.Mutex.Unlock()
		return
	}
	if *message.Ready {
		if client.Role != "for" && client.Role != "against" {
			room.Mutex.Unlock()
			_ = client.SafeWriteJSON(map[string]interface{}{
				"type":   "readyRejected",
				"reason": "select For or Against before marking yourself ready",
				"ready":  client.Ready,
			})
			return
		}
		for _, other := range room.Clients {
			if other != client && !other.IsSpectator && other.Role == client.Role {
				room.Mutex.Unlock()
				_ = client.SafeWriteJSON(map[string]interface{}{
					"type":   "readyRejected",
					"reason": "you and your opponent must choose different stances",
					"ready":  client.Ready,
				})
				return
			}
		}
	}
	client.Ready = *message.Ready
	message.UserID = client.UserID
	room.Mutex.Unlock()

	// Broadcast ready status to other clients
	for _, r := range snapshotRecipients(room, conn) {
		if err := r.SafeWriteJSON(message); err != nil {
		}
	}

	// Reconnecting clients recover readiness from the participant snapshot.
	broadcastParticipants(room)
}

// handleMuteRequest handles mute requests
func handleMuteRequest(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	room.Mutex.Lock()
	client.IsMuted = true
	room.Mutex.Unlock()

	// Broadcast mute status to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":     "muteStatus",
			"userId":   client.UserID,
			"username": client.Username,
			"isMuted":  true,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// handleUnmuteRequest handles unmute requests
func handleUnmuteRequest(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	room.Mutex.Lock()
	client.IsMuted = false
	room.Mutex.Unlock()

	// Broadcast unmute status to other clients
	for _, r := range snapshotRecipients(room, conn) {
		response := map[string]interface{}{
			"type":     "muteStatus",
			"userId":   client.UserID,
			"username": client.Username,
			"isMuted":  false,
		}
		if err := r.SafeWriteJSON(response); err != nil {
		}
	}
}

// getUserDetails fetches user details from database
func getUserDetails(email string) (string, string, string, int, error) {
	// Query user document using email
	userCollection := db.MongoDatabase.Collection("users")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var user struct {
		ID          primitive.ObjectID `bson:"_id"`
		Email       string             `bson:"email"`
		DisplayName string             `bson:"displayName"`
		AvatarURL   string             `bson:"avatarUrl"`
		Rating      float64            `bson:"rating"`
	}

	err := userCollection.FindOne(ctx, bson.M{"email": email}).Decode(&user)
	if err != nil {
		return "", "", "", 0, err
	}

	rating := int(math.Round(user.Rating))
	return user.ID.Hex(), user.DisplayName, user.AvatarURL, rating, nil
}

// handleConcede handles concede requests from active debaters.
func handleConcede(room *Room, conn *websocket.Conn, message Message, client *Client, roomID string) {
	var opponent *Client
	var sender *Client
	var prevPhase string

	room.Mutex.Lock()
	var exists bool
	sender, exists = room.Clients[conn]
	if !exists || sender.IsSpectator {
		room.Mutex.Unlock()
		return
	}
	currentPhase := room.Phase
	if currentPhase == "" || currentPhase == setupPhase || currentPhase == finishedPhase || currentPhase == concededPhase {
		room.Mutex.Unlock()
		return
	}
	prevPhase = currentPhase
	room.Phase = concededPhase
	for _, c := range room.Clients {
		if !c.IsSpectator && c.UserID != sender.UserID {
			opponent = c
			break
		}
	}
	room.Mutex.Unlock()

	if err := persistRoomState(roomID, bson.M{
		"status":    concededPhase,
		"phase":     concededPhase,
		"updatedAt": time.Now(),
	}); err != nil {
		room.Mutex.Lock()
		if room.Phase == concededPhase {
			room.Phase = prevPhase
		}
		room.Mutex.Unlock()
		_ = sender.SafeWriteJSON(map[string]interface{}{
			"type":   "concedeRejected",
			"reason": "failed to persist concede state, please try again",
		})
		return
	}

	// Broadcast concede message to all clients (including spectators)
	broadcastMessage := Message{
		Type:     "concede",
		Room:     roomID,
		Username: sender.Username,
		UserID:   sender.UserID,
		Content:  "User conceded the debate",
	}
	for _, r := range snapshotRecipients(room, nil) {
		r.SafeWriteJSON(broadcastMessage)
	}

	if opponent != nil {
		// Update ratings
		// User lost (0.0), Opponent won (1.0)
		userID, _ := primitive.ObjectIDFromHex(sender.UserID)
		opponentID, _ := primitive.ObjectIDFromHex(opponent.UserID)

		_, _, err := services.UpdateRatings(userID, opponentID, 0.0, time.Now())
		if err != nil {
			log.Printf("Error updating ratings after concede: %v", err)
		}
	}
}

var persistRoomState = func(roomID string, fields bson.M) error {
	if db.MongoDatabase == nil || roomID == "" || len(fields) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := db.MongoDatabase.Collection("rooms").UpdateOne(ctx, bson.M{"_id": roomID}, bson.M{"$set": fields}); err != nil {
		log.Printf("[ws] failed to persist room state for room=%s: %v", roomID, err)
		return err
	}
	return nil
}
