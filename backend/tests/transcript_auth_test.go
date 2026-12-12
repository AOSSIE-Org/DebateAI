package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"arguehub/controllers"
	"arguehub/internal/testkit"
	"arguehub/middlewares"
	"arguehub/models"
	"arguehub/routes"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func newTranscriptTestRouter() *gin.Engine {
	router := gin.New()
	authed := router.Group("/")
	authed.Use(middlewares.AuthMiddleware(testkit.ConfigPath()))
	routes.SetupTranscriptRoutes(authed)
	authed.POST("/rooms/:id/join", routes.JoinRoomHandler)
	return router
}

func TestSubmitTranscriptsRejectsClientSuppliedOpponentFieldsWithoutDB(t *testing.T) {
	router := gin.New()
	router.POST("/submit-transcripts", func(c *gin.Context) {
		c.Set("email", "attacker@example.com")
		controllers.SubmitTranscripts(c)
	})

	cases := []struct {
		name string
		body map[string]any
	}{
		{
			name: "opponentTranscripts supplied",
			body: map[string]any{
				"roomId":      "fake-room-1",
				"role":        "for",
				"transcripts": map[string]string{"openingFor": "My strong argument"},
				"opponentTranscripts": map[string]string{
					"openingAgainst": "I forfeit",
				},
			},
		},
		{
			name: "opponentEmail supplied",
			body: map[string]any{
				"roomId":        "fake-room-2",
				"role":          "for",
				"transcripts":   map[string]string{"openingFor": "My strong argument"},
				"opponentEmail": "victim@example.com",
			},
		},
		{
			name: "opponentId supplied",
			body: map[string]any{
				"roomId":      "fake-room-3",
				"role":        "for",
				"transcripts": map[string]string{"openingFor": "My strong argument"},
				"opponentId":  primitive.NewObjectID().Hex(),
			},
		},
		{
			name: "opponentRole supplied",
			body: map[string]any{
				"roomId":       "fake-room-4",
				"role":         "for",
				"transcripts":  map[string]string{"openingFor": "My strong argument"},
				"opponentRole": "against",
			},
		},
		{
			name: "invalid role",
			body: map[string]any{
				"roomId":      "fake-room-5",
				"role":        "spectator",
				"transcripts": map[string]string{"openingFor": "My strong argument"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := perform(router, http.MethodPost, "/submit-transcripts", tc.body, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

func TestGetDebateResultRequiresAuthentication(t *testing.T) {
	router := newTranscriptTestRouter()
	rec := perform(router, http.MethodGet, "/debate-results/123456", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func TestSubmitTranscripts1v1AuthorizationAndRoomIntegrity(t *testing.T) {
	database := testkit.ConnectMongo(t)
	router := newTranscriptTestRouter()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	forUserID := primitive.NewObjectID()
	againstUserID := primitive.NewObjectID()
	outsiderID := primitive.NewObjectID()

	users := []any{
		models.User{ID: forUserID, Email: "for@example.com", DisplayName: "ForUser", IsVerified: true, Rating: 1200, RD: 350, Volatility: 0.06},
		models.User{ID: againstUserID, Email: "against@example.com", DisplayName: "AgainstUser", IsVerified: true, Rating: 1200, RD: 350, Volatility: 0.06},
		models.User{ID: outsiderID, Email: "outsider@example.com", DisplayName: "Outsider", IsVerified: true, Rating: 1200, RD: 350, Volatility: 0.06},
	}
	if _, err := database.Collection("users").InsertMany(ctx, users); err != nil {
		t.Fatalf("seed users: %v", err)
	}

	rooms := []any{
		bson.M{
			"_id":     "900001",
			"type":    "public",
			"ownerId": forUserID.Hex(),
			"status":  "finished",
			"phase":   "finished",
			"debaterRoles": bson.M{
				forUserID.Hex():     "for",
				againstUserID.Hex(): "against",
			},
			"participants": []bson.M{
				{"id": forUserID.Hex(), "email": "for@example.com", "username": "ForUser", "elo": 1200},
				{"id": againstUserID.Hex(), "email": "against@example.com", "username": "AgainstUser", "elo": 1200},
			},
		},
		bson.M{
			"_id":     "900002",
			"type":    "public",
			"ownerId": forUserID.Hex(),
			"status":  "active",
			"phase":   "openingFor",
			"debaterRoles": bson.M{
				forUserID.Hex():     "for",
				againstUserID.Hex(): "against",
			},
			"participants": []bson.M{
				{"id": forUserID.Hex(), "email": "for@example.com", "username": "ForUser", "elo": 1200},
				{"id": againstUserID.Hex(), "email": "against@example.com", "username": "AgainstUser", "elo": 1200},
			},
		},
		bson.M{
			"_id":     "900003",
			"type":    "public",
			"ownerId": forUserID.Hex(),
			"status":  "conceded",
			"phase":   "conceded",
			"debaterRoles": bson.M{
				forUserID.Hex():     "for",
				againstUserID.Hex(): "against",
			},
			"participants": []bson.M{
				{"id": forUserID.Hex(), "email": "for@example.com", "username": "ForUser", "elo": 1200},
				{"id": againstUserID.Hex(), "email": "against@example.com", "username": "AgainstUser", "elo": 1200},
			},
		},
	}
	if _, err := database.Collection("rooms").InsertMany(ctx, rooms); err != nil {
		t.Fatalf("seed rooms: %v", err)
	}

	forToken := signSubjectToken(t, "for@example.com", time.Now().Add(time.Hour))
	againstToken := signSubjectToken(t, "against@example.com", time.Now().Add(time.Hour))
	outsiderToken := signSubjectToken(t, "outsider@example.com", time.Now().Add(time.Hour))

	forHeaders := map[string]string{"Authorization": "Bearer " + forToken}
	againstHeaders := map[string]string{"Authorization": "Bearer " + againstToken}
	outsiderHeaders := map[string]string{"Authorization": "Bearer " + outsiderToken}

	// Non-existent room cannot be fabricated
	rec := perform(router, http.MethodPost, "/submit-transcripts", map[string]any{
		"roomId":      "999999",
		"role":        "for",
		"transcripts": map[string]string{"openingFor": "Forged opening"},
	}, forHeaders)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("non-existent room status = %d, want 404, body = %s", rec.Code, rec.Body.String())
	}

	// Outsider cannot submit transcripts or read debate results for a finished room
	rec = perform(router, http.MethodPost, "/submit-transcripts", map[string]any{
		"roomId":      "900001",
		"role":        "for",
		"transcripts": map[string]string{"openingFor": "Outsider attack"},
	}, outsiderHeaders)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outsider submit status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodGet, "/debate-results/900001", nil, outsiderHeaders)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outsider result status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}

	// Outsider cannot join a full or finished room
	rec = perform(router, http.MethodPost, "/rooms/900001/join", nil, outsiderHeaders)
	if rec.Code != http.StatusConflict {
		t.Fatalf("outsider join finished room status = %d, want 409, body = %s", rec.Code, rec.Body.String())
	}

	// Active or conceded rooms cannot be submitted for judging
	for _, unfinishedID := range []string{"900002", "900003"} {
		rec = perform(router, http.MethodPost, "/submit-transcripts", map[string]any{
			"roomId":      unfinishedID,
			"role":        "for",
			"transcripts": map[string]string{"openingFor": "Premature submission"},
		}, forHeaders)
		if rec.Code != http.StatusConflict {
			t.Fatalf("room %s submit status = %d, want 409, body = %s", unfinishedID, rec.Code, rec.Body.String())
		}
	}

	// Participant cannot submit under opponent's role
	rec = perform(router, http.MethodPost, "/submit-transcripts", map[string]any{
		"roomId":      "900001",
		"role":        "against",
		"transcripts": map[string]string{"openingAgainst": "I forfeit"},
	}, forHeaders)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong role status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}

	// Participant cannot supply opponentTranscripts
	rec = perform(router, http.MethodPost, "/submit-transcripts", map[string]any{
		"roomId":              "900001",
		"role":                "for",
		"transcripts":         map[string]string{"openingFor": "My real speech"},
		"opponentTranscripts": map[string]string{"openingAgainst": "I forfeit"},
	}, forHeaders)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("opponentTranscripts status = %d, want 400, body = %s", rec.Code, rec.Body.String())
	}

	// First participant submits their own side -> waits for opponent
	rec = perform(router, http.MethodPost, "/submit-transcripts", map[string]any{
		"roomId":      "900001",
		"role":        "for",
		"transcripts": map[string]string{"openingFor": "My real speech"},
	}, forHeaders)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid for submit status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	if msg, _ := decodeBody(t, rec)["message"].(string); msg != "Waiting for opponent submission" {
		t.Fatalf("message = %q, want Waiting for opponent submission", msg)
	}

	// Authorized opponent polling before judgment sees 202 Judgment pending
	rec = perform(router, http.MethodGet, "/debate-results/900001", nil, againstHeaders)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("opponent pending result status = %d, want 202, body = %s", rec.Code, rec.Body.String())
	}
}
