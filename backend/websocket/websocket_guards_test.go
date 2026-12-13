package websocket

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arguehub/internal/testkit"
	"arguehub/models"
	"arguehub/utils"

	"github.com/gin-gonic/gin"
	gorilla "github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestBuildParticipantsMessageIncludesTopic(t *testing.T) {
	conn := &gorilla.Conn{}
	room := &Room{
		Phase: "openingFor",
		Topic: "Should AI be open source?",
		Clients: map[*gorilla.Conn]*Client{
			conn: {
				UserID:   "user-1",
				Username: "Alice",
				Email:    "alice@example.com",
				Role:     "for",
				Ready:    true,
			},
		},
	}

	msg := buildParticipantsMessage(room)
	if got, _ := msg["topic"].(string); got != "Should AI be open source?" {
		t.Fatalf("topic = %q, want %q", got, "Should AI be open source?")
	}
	if got, _ := msg["phase"].(string); got != "openingFor" {
		t.Fatalf("phase = %q, want openingFor", got)
	}
}

func TestHandleConcedeGuardsSpectatorAndPhases(t *testing.T) {
	origPersist := persistRoomState
	t.Cleanup(func() { persistRoomState = origPersist })
	persistRoomState = func(roomID string, fields bson.M) error { return nil }

	t.Run("spectator cannot concede active room", func(t *testing.T) {
		spectatorConn := &gorilla.Conn{}
		debaterConn := &gorilla.Conn{}
		room := &Room{
			Phase: "openingFor",
			Clients: map[*gorilla.Conn]*Client{
				spectatorConn: {UserID: "spec-1", IsSpectator: true},
				debaterConn:   {UserID: "deb-1", Role: "for"},
			},
		}

		handleConcede(room, spectatorConn, Message{Type: "concede"}, room.Clients[spectatorConn], "room-1")
		if room.Phase != "openingFor" {
			t.Fatalf("room.Phase changed to %q by spectator", room.Phase)
		}
	})

	for _, phase := range []string{"", setupPhase, finishedPhase, concededPhase} {
		t.Run("rejects concede in phase "+phase, func(t *testing.T) {
			debaterConn := &gorilla.Conn{}
			room := &Room{
				Phase: phase,
				Clients: map[*gorilla.Conn]*Client{
					debaterConn: {UserID: "deb-1", Role: "for"},
				},
			}

			handleConcede(room, debaterConn, Message{Type: "concede"}, room.Clients[debaterConn], "room-1")
			if room.Phase != phase {
				t.Fatalf("room.Phase = %q, want unchanged %q", room.Phase, phase)
			}
		})
	}
}

func TestHandleConcedeAndPhaseChangeRevertOnPersistenceError(t *testing.T) {
	origPersist := persistRoomState
	t.Cleanup(func() { persistRoomState = origPersist })

	gin.SetMode(gin.TestMode)
	up := gorilla.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

	var serverConn *gorilla.Conn
	connReady := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err == nil {
			serverConn = c
			close(connReady)
		}
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	clientConn, resp, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial local ws: %v", err)
	}
	t.Cleanup(func() {
		clientConn.Close()
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
	})
	<-connReady
	t.Cleanup(func() { serverConn.Close() })

	t.Run("handlePhaseChange reverts phase and roles when persistence fails", func(t *testing.T) {
		persistRoomState = func(roomID string, fields bson.M) error {
			return errors.New("transient mongo error")
		}

		peerConn := &gorilla.Conn{}
		room := &Room{
			Phase: setupPhase,
			Clients: map[*gorilla.Conn]*Client{
				serverConn: {Conn: serverConn, UserID: "u-for", Role: "for", Ready: true},
				peerConn:   {Conn: peerConn, UserID: "u-against", Role: "against", Ready: true},
			},
		}

		handlePhaseChange(room, serverConn, Message{Type: "phaseChange", Phase: "openingFor"}, "room-fail")
		if room.Phase != setupPhase {
			t.Fatalf("room.Phase = %q, want reverted %q", room.Phase, setupPhase)
		}
		if len(room.DebaterRoles) != 0 {
			t.Fatalf("room.DebaterRoles = %v, want reverted empty map", room.DebaterRoles)
		}
		if room.Clients[peerConn].IsMuted {
			t.Fatal("peer IsMuted should not be mutated when persistence fails")
		}

		var msg map[string]any
		if err := clientConn.ReadJSON(&msg); err != nil {
			t.Fatalf("read phaseChangeRejected: %v", err)
		}
		if msg["type"] != "phaseChangeRejected" {
			t.Fatalf("expected phaseChangeRejected, got %#v", msg)
		}
	})

	t.Run("handleConcede reverts phase when persistence fails", func(t *testing.T) {
		persistRoomState = func(roomID string, fields bson.M) error {
			return errors.New("transient mongo error")
		}

		room := &Room{
			Phase: "openingFor",
			Clients: map[*gorilla.Conn]*Client{
				serverConn: {Conn: serverConn, UserID: "u-for", Role: "for", Ready: true},
			},
		}

		handleConcede(room, serverConn, Message{Type: "concede"}, room.Clients[serverConn], "room-fail")
		if room.Phase != "openingFor" {
			t.Fatalf("room.Phase = %q, want reverted openingFor", room.Phase)
		}

		var msg map[string]any
		if err := clientConn.ReadJSON(&msg); err != nil {
			t.Fatalf("read concedeRejected: %v", err)
		}
		if msg["type"] != "concedeRejected" {
			t.Fatalf("expected concedeRejected, got %#v", msg)
		}
	})
}

func TestWebsocketAuthorizationAndReconnection(t *testing.T) {
	database := testkit.ConnectMongo(t)
	utils.SetJWTSecret(testkit.JWTSecret)

	ctx := context.Background()
	now := time.Now()
	aliceID := primitive.NewObjectID()
	bobID := primitive.NewObjectID()
	outsiderID := primitive.NewObjectID()

	users := []any{
		models.User{ID: aliceID, Email: "ws-alice@debateai.test", DisplayName: "Alice", Rating: 1500, IsVerified: true, CreatedAt: now, UpdatedAt: now},
		models.User{ID: bobID, Email: "ws-bob@debateai.test", DisplayName: "Bob", Rating: 1500, IsVerified: true, CreatedAt: now, UpdatedAt: now},
		models.User{ID: outsiderID, Email: "ws-outsider@debateai.test", DisplayName: "Outsider", Rating: 1500, IsVerified: true, CreatedAt: now, UpdatedAt: now},
	}
	if _, err := database.Collection("users").InsertMany(ctx, users); err != nil {
		t.Fatalf("insert users: %v", err)
	}

	roomsSeed := []any{
		bson.M{
			"_id":     "ws-finished-1",
			"type":    "public",
			"ownerId": aliceID.Hex(),
			"status":  "finished",
			"phase":   "finished",
			"topic":   "Persisted Debate Topic",
			"debaterRoles": bson.M{
				aliceID.Hex(): "for",
				bobID.Hex():   "against",
			},
			"participants": []bson.M{
				{"id": aliceID.Hex(), "email": "ws-alice@debateai.test", "username": "Alice"},
				{"id": bobID.Hex(), "email": "ws-bob@debateai.test", "username": "Bob"},
			},
		},
		bson.M{
			"_id":     "ws-conceded-1",
			"type":    "public",
			"ownerId": aliceID.Hex(),
			"status":  "conceded",
			"phase":   "conceded",
			"topic":   "Conceded Debate Topic",
			"debaterRoles": bson.M{
				aliceID.Hex(): "for",
				bobID.Hex():   "against",
			},
			"participants": []bson.M{
				{"id": aliceID.Hex(), "email": "ws-alice@debateai.test", "username": "Alice"},
				{"id": bobID.Hex(), "email": "ws-bob@debateai.test", "username": "Bob"},
			},
		},
		bson.M{
			"_id":    "ws-matchmaking-1",
			"type":   "public",
			"status": "waiting",
			"participants": []bson.M{
				{"id": aliceID.Hex(), "email": "ws-alice@debateai.test", "username": "Alice"},
				{"id": bobID.Hex(), "email": "ws-bob@debateai.test", "username": "Bob"},
			},
		},
	}
	if _, err := database.Collection("rooms").InsertMany(ctx, roomsSeed); err != nil {
		t.Fatalf("insert rooms: %v", err)
	}
	t.Cleanup(func() {
		roomsMutex.Lock()
		delete(rooms, "ws-finished-1")
		delete(rooms, "ws-conceded-1")
		delete(rooms, "ws-matchmaking-1")
		roomsMutex.Unlock()
	})

	aliceToken, _ := utils.GenerateJWTToken(aliceID.Hex(), "ws-alice@debateai.test")
	outsiderToken, _ := utils.GenerateJWTToken(outsiderID.Hex(), "ws-outsider@debateai.test")

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ws", WebsocketHandler)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	// 1. Unauthorized non-participant receives 403 Forbidden
	for _, rid := range []string{"ws-finished-1", "ws-conceded-1", "ws-matchmaking-1"} {
		header := http.Header{}
		header.Set("Authorization", "Bearer "+outsiderToken)
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?room=" + rid
		conn, resp, err := gorilla.DefaultDialer.Dial(wsURL, header)
		if err == nil {
			conn.Close()
			t.Fatalf("outsider unexpectedly connected to room %s", rid)
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			code := 0
			if resp != nil {
				code = resp.StatusCode
			}
			t.Fatalf("room %s outsider status = %d, want 403", rid, code)
		}
		resp.Body.Close()
	}

	// 2. Reconnecting to finished and conceded rooms restores phase, role, and topic
	for _, tc := range []struct {
		roomID    string
		wantPhase string
		wantTopic string
	}{
		{roomID: "ws-finished-1", wantPhase: "finished", wantTopic: "Persisted Debate Topic"},
		{roomID: "ws-conceded-1", wantPhase: "conceded", wantTopic: "Conceded Debate Topic"},
	} {
		conn, resp := dialRoom(t, srv.URL, tc.roomID, aliceToken)
		if resp.StatusCode != http.StatusSwitchingProtocols {
			t.Fatalf("reconnect %s status = %d", tc.roomID, resp.StatusCode)
		}
		msgs := readMessages(conn)
		select {
		case msg := <-msgs:
			if msg["type"] != "roomParticipants" {
				t.Fatalf("first message type = %v, want roomParticipants", msg["type"])
			}
			if msg["phase"] != tc.wantPhase {
				t.Fatalf("restored phase = %v, want %s", msg["phase"], tc.wantPhase)
			}
			if msg["topic"] != tc.wantTopic {
				t.Fatalf("restored topic = %v, want %s", msg["topic"], tc.wantTopic)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for roomParticipants on %s", tc.roomID)
		}
		conn.Close()
	}

	// 3. Matchmaking room without ownerId falls back OwnerID to first participant and persists topic
	mmConn, _ := dialRoom(t, srv.URL, "ws-matchmaking-1", aliceToken)
	defer mmConn.Close()
	mmMsgs := readMessages(mmConn)
	<-mmMsgs // initial roomParticipants

	if err := mmConn.WriteJSON(Message{Type: "topicChange", Topic: "Matchmaking Topic"}); err != nil {
		t.Fatalf("send topicChange: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var updated struct {
			Topic string `bson:"topic"`
		}
		if err := database.Collection("rooms").FindOne(ctx, bson.M{"_id": "ws-matchmaking-1"}).Decode(&updated); err == nil && updated.Topic == "Matchmaking Topic" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("matchmaking room topic was not persisted by fallback owner")
}
