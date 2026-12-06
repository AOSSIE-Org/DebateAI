package websocket

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arguehub/db"
	"arguehub/internal/testkit"
	"arguehub/models"
	"arguehub/utils"

	"github.com/gin-gonic/gin"
	gorilla "github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestWebsocketBroadcastReachesOtherClient(t *testing.T) {
	database := testkit.ConnectMongo(t)
	utils.SetJWTSecret(testkit.JWTSecret)

	ctx := context.Background()
	now := time.Now()
	alice := models.User{Email: "alice@debateai.test", DisplayName: "Alice", Nickname: "Alice", Rating: 1500, IsVerified: true, CreatedAt: now, UpdatedAt: now}
	bob := models.User{Email: "bob@debateai.test", DisplayName: "Bob", Nickname: "Bob", Rating: 1500, IsVerified: true, CreatedAt: now, UpdatedAt: now}
	aliceResult, err := database.Collection("users").InsertOne(ctx, alice)
	if err != nil {
		t.Fatalf("insert alice: %v", err)
	}
	bobResult, err := database.Collection("users").InsertOne(ctx, bob)
	if err != nil {
		t.Fatalf("insert bob: %v", err)
	}

	roomID := "room-broadcast-1"
	_, err = database.Collection("rooms").InsertOne(ctx, bson.M{
		"_id":        roomID,
		"type":       "public",
		"ownerId":    aliceResult.InsertedID.(primitive.ObjectID).Hex(),
		"unfinished": true,
		"participants": []bson.M{
			{"id": aliceResult.InsertedID.(primitive.ObjectID).Hex()},
			{"id": bobResult.InsertedID.(primitive.ObjectID).Hex()},
		},
	})
	if err != nil {
		t.Fatalf("insert room: %v", err)
	}
	t.Cleanup(func() {
		roomsMutex.Lock()
		delete(rooms, roomID)
		roomsMutex.Unlock()
	})

	aliceToken, err := utils.GenerateJWTToken("alice", alice.Email)
	if err != nil {
		t.Fatalf("alice token: %v", err)
	}
	bobToken, err := utils.GenerateJWTToken("bob", bob.Email)
	if err != nil {
		t.Fatalf("bob token: %v", err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ws", WebsocketHandler)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	aliceConn, aliceResp := dialRoom(t, server.URL, roomID, aliceToken)
	bobConn, bobResp := dialRoom(t, server.URL, roomID, bobToken)
	t.Cleanup(func() { aliceConn.Close() })
	t.Cleanup(func() { bobConn.Close() })
	if aliceResp.StatusCode != http.StatusSwitchingProtocols || bobResp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("handshake alice=%d bob=%d", aliceResp.StatusCode, bobResp.StatusCode)
	}

	aliceMsgs := readMessages(aliceConn)
	bobMsgs := readMessages(bobConn)

	if err := aliceConn.WriteJSON(Message{Type: "message", Content: "ping-from-alice"}); err != nil {
		t.Fatalf("write: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg, ok := <-bobMsgs:
			if !ok {
				t.Fatal("bob connection closed before the chat message")
			}
			if msg["type"] == "message" && msg["content"] == "ping-from-alice" && msg["username"] == "Alice" {
				assertSenderDoesNotReceive(t, aliceMsgs, "ping-from-alice")
				_ = aliceConn.Close()
				_ = bobConn.Close()
				var persistedRoom bson.M
				if err := database.Collection("rooms").FindOne(ctx, bson.M{"_id": roomID}).Decode(&persistedRoom); err != nil {
					t.Fatalf("load room after disconnect: %v", err)
				}
				if persistedRoom["unfinished"] != true {
					t.Fatalf("disconnect marked room finished: unfinished = %#v", persistedRoom["unfinished"])
				}
				return
			}
		case <-deadline:
			t.Fatal("bob did not receive alice's chat message")
		}
	}
}

func TestMarkRoomFinishedAllowsParticipationAgain(t *testing.T) {
	database := testkit.ConnectMongo(t)
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	ctx := context.Background()
	userID := "finished-debate-user"
	if _, err := database.Collection("rooms").InsertOne(ctx, bson.M{
		"_id":          "finished-room",
		"unfinished":   true,
		"participants": []bson.M{{"id": userID}},
	}); err != nil {
		t.Fatalf("insert unfinished room: %v", err)
	}

	if err := markRoomFinished("finished-room"); err != nil {
		t.Fatalf("mark room finished: %v", err)
	}
	if err := markRoomFinished("finished-room"); err != nil {
		t.Fatalf("repeat completion: %v", err)
	}
	if _, err := database.Collection("rooms").InsertOne(ctx, bson.M{
		"_id":          "next-room",
		"unfinished":   true,
		"participants": []bson.M{{"id": userID}},
	}); err != nil {
		t.Fatalf("participate after completion: %v", err)
	}
}

func TestCloseRoomFinishesInMemoryRoom(t *testing.T) {
	database := testkit.ConnectMongo(t)
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	const roomID = "explicitly-closed-room"
	if _, err := database.Collection("rooms").InsertOne(context.Background(), bson.M{
		"_id":          roomID,
		"unfinished":   true,
		"participants": []bson.M{{"id": "room-creator"}},
	}); err != nil {
		t.Fatalf("insert unfinished room: %v", err)
	}

	room := &Room{Clients: make(map[*gorilla.Conn]*Client), Phase: "openingFor"}
	roomsMutex.Lock()
	rooms[roomID] = room
	roomsMutex.Unlock()
	t.Cleanup(func() {
		roomsMutex.Lock()
		delete(rooms, roomID)
		roomsMutex.Unlock()
	})

	if err := CloseRoom(roomID); err != nil {
		t.Fatalf("close room: %v", err)
	}
	room.Mutex.Lock()
	phase := room.Phase
	room.Mutex.Unlock()
	if phase != "finished" {
		t.Fatalf("in-memory phase = %q, want finished", phase)
	}
}

func dialRoom(t *testing.T, serverURL, roomID, token string) (*gorilla.Conn, *http.Response) {
	t.Helper()
	header := http.Header{}
	header.Set("Authorization", "Bearer "+token)
	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + "/ws?room=" + roomID
	conn, resp, err := gorilla.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		body := ""
		if resp != nil && resp.Body != nil {
			raw, _ := io.ReadAll(resp.Body)
			body = string(raw)
			resp.Body.Close()
		}
		t.Fatalf("dial %s: %v body %s", wsURL, err, body)
	}
	t.Cleanup(func() {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
	})
	return conn, resp
}

func readMessages(conn *gorilla.Conn) <-chan map[string]any {
	out := make(chan map[string]any, 32)
	go func() {
		defer close(out)
		for {
			var msg map[string]any
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			out <- msg
		}
	}()
	return out
}

func assertSenderDoesNotReceive(t *testing.T, messages <-chan map[string]any, content string) {
	t.Helper()
	timer := time.NewTimer(200 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case msg, ok := <-messages:
			if !ok {
				return
			}
			if msg["type"] == "message" && msg["content"] == content {
				t.Fatalf("sender received their own chat message: %#v", msg)
			}
		case <-timer.C:
			return
		}
	}
}
