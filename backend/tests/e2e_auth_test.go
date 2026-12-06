package tests

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"arguehub/db"
	"arguehub/internal/testkit"
	"arguehub/models"
	"arguehub/structs"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestAuthDatabaseFlow(t *testing.T) {
	database := testkit.ConnectMongo(t)
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	testkit.StartSMTP(t)
	router := newAppRouter()

	email := "flow@debateai.test"
	password := "Password123!"
	ctx := context.Background()

	rec := perform(router, http.MethodPost, "/signup", structs.SignUpRequest{
		Email:    email,
		Password: password,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("signup status = %d, body %s", rec.Code, rec.Body.String())
	}

	var created models.User
	if err := database.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&created); err != nil {
		t.Fatalf("load signed up user: %v", err)
	}
	if created.IsVerified {
		t.Fatal("new user should be unverified until the code is confirmed")
	}
	if created.VerificationCode == "" {
		t.Fatal("signup should store a verification code")
	}
	if created.Password == password {
		t.Fatal("password must be stored as a hash")
	}

	rec = perform(router, http.MethodPost, "/login", structs.LoginRequest{Email: email, Password: password}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unverified login status = %d, body %s", rec.Code, rec.Body.String())
	}
	if code, _ := decodeBody(t, rec)["code"].(string); code != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("unverified login code = %q", code)
	}

	rec = perform(router, http.MethodPost, "/signup", structs.SignUpRequest{Email: email, Password: password}, nil)
	if rec.Code != http.StatusBadRequest || errorText(t, rec) != "User already exists" {
		t.Fatalf("duplicate signup = %d %s", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodPost, "/verifyEmail", structs.VerifyEmailRequest{
		Email:            email,
		ConfirmationCode: created.VerificationCode,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body %s", rec.Code, rec.Body.String())
	}
	verifyBody := decodeBody(t, rec)
	accessToken, _ := verifyBody["accessToken"].(string)
	assertTokenSubject(t, accessToken, email)

	authHeader := map[string]string{"Authorization": "Bearer " + accessToken}
	rec = perform(router, http.MethodPost, "/verifyToken", nil, authHeader)
	if rec.Code != http.StatusOK {
		t.Fatalf("verifyToken status = %d, body %s", rec.Code, rec.Body.String())
	}

	unknown := signSubjectToken(t, "missing@debateai.test", time.Now().Add(time.Hour))
	rec = perform(router, http.MethodPost, "/verifyToken", nil, map[string]string{"Authorization": "Bearer " + unknown})
	if rec.Code != http.StatusUnauthorized || errorText(t, rec) != "User not found" {
		t.Fatalf("unknown user token = %d %s", rec.Code, rec.Body.String())
	}

	expired := signSubjectToken(t, email, time.Now().Add(-time.Minute))
	rec = perform(router, http.MethodPost, "/verifyToken", nil, map[string]string{"Authorization": "Bearer " + expired})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired verifyToken status = %d, body %s", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodPost, "/login", structs.LoginRequest{Email: email, Password: "WrongPassword123!"}, nil)
	if rec.Code != http.StatusUnauthorized || errorText(t, rec) != "Invalid email or password" {
		t.Fatalf("wrong password = %d %s", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodPost, "/login", structs.LoginRequest{Email: email, Password: password}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body %s", rec.Code, rec.Body.String())
	}
	loginToken, _ := decodeBody(t, rec)["accessToken"].(string)
	assertTokenSubject(t, loginToken, email)
	authHeader = map[string]string{"Authorization": "Bearer " + loginToken}

	rec = perform(router, http.MethodPut, "/user/updateprofile", map[string]string{
		"displayName": "FlowUser",
		"bio":         "Hello",
		"twitter":     "debater",
	}, authHeader)
	if rec.Code != http.StatusOK {
		t.Fatalf("profile update status = %d, body %s", rec.Code, rec.Body.String())
	}

	// UpdateProfile writes every JSON field. Omitted fields become empty.
	rec = perform(router, http.MethodPut, "/user/updateprofile", map[string]string{"bio": "Only bio"}, authHeader)
	if rec.Code != http.StatusOK {
		t.Fatalf("partial profile body status = %d, body %s", rec.Code, rec.Body.String())
	}
	var updated models.User
	if err := database.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&updated); err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if updated.Bio != "Only bio" || updated.DisplayName != "" || updated.Twitter != "" {
		t.Fatalf("profile overwrite = displayName %q bio %q twitter %q", updated.DisplayName, updated.Bio, updated.Twitter)
	}

	_, err := database.Collection("users").InsertOne(ctx, models.User{
		Email:       "other@debateai.test",
		DisplayName: "TakenName",
		Nickname:    "TakenName",
		IsVerified:  true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	})
	if err != nil {
		t.Fatalf("insert other user: %v", err)
	}
	rec = perform(router, http.MethodPut, "/user/updateprofile", map[string]string{
		"displayName": "TakenName",
		"bio":         "Only bio",
	}, authHeader)
	if rec.Code != http.StatusConflict || errorText(t, rec) != "Display name already taken" {
		t.Fatalf("display name conflict = %d %s", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodPost, "/rooms", map[string]string{"type": "public"}, authHeader)
	if rec.Code != http.StatusOK {
		t.Fatalf("create room status = %d, body %s", rec.Code, rec.Body.String())
	}
	roomBody := decodeBody(t, rec)
	roomID, _ := roomBody["id"].(string)
	if roomID == "" || roomBody["type"] != "public" {
		t.Fatalf("room response = %s", rec.Body.String())
	}
	var stored bson.M
	if err := database.Collection("rooms").FindOne(ctx, bson.M{"_id": roomID}).Decode(&stored); err != nil {
		t.Fatalf("room was not stored: %v", err)
	}
	if stored["ownerId"] != updated.ID.Hex() {
		t.Fatalf("room owner = %#v, want %s", stored["ownerId"], updated.ID.Hex())
	}

	rec = perform(router, http.MethodPost, "/rooms", map[string]string{"type": "public"}, authHeader)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second room create status = %d, want %d, body %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
	if _, err := database.Collection("rooms").InsertOne(ctx, bson.M{
		"_id":          "second-room",
		"unfinished":   true,
		"participants": []bson.M{{"id": "another-user"}},
	}); err != nil {
		t.Fatalf("insert second room: %v", err)
	}
	rec = perform(router, http.MethodPost, "/rooms/second-room/join", nil, authHeader)
	if rec.Code != http.StatusConflict {
		t.Fatalf("join second room status = %d, want %d, body %s", rec.Code, http.StatusConflict, rec.Body.String())
	}

	rec = perform(router, http.MethodGet, "/rooms/my-active", nil, authHeader)
	if rec.Code != http.StatusOK || decodeBody(t, rec)["id"] != roomID {
		t.Fatalf("get own unfinished room = %d %s", rec.Code, rec.Body.String())
	}

	otherToken := signSubjectToken(t, "other@debateai.test", time.Now().Add(time.Hour))
	otherAuth := map[string]string{"Authorization": "Bearer " + otherToken}
	rec = perform(router, http.MethodGet, "/rooms/my-active", nil, otherAuth)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get another user's room = %d %s, want 404", rec.Code, rec.Body.String())
	}
	rec = perform(router, http.MethodPost, "/rooms/"+roomID+"/close", nil, otherAuth)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-creator close status = %d %s, want 403", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodPost, "/rooms/"+roomID+"/close", nil, authHeader)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator close status = %d %s", rec.Code, rec.Body.String())
	}
	var closed bson.M
	if err := database.Collection("rooms").FindOne(ctx, bson.M{"_id": roomID}).Decode(&closed); err != nil {
		t.Fatalf("load closed room: %v", err)
	}
	if closed["unfinished"] != false {
		t.Fatalf("closed room unfinished = %#v, want false", closed["unfinished"])
	}
	rec = perform(router, http.MethodGet, "/rooms/my-active", nil, authHeader)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get room after close = %d %s, want 404", rec.Code, rec.Body.String())
	}
	rec = perform(router, http.MethodPost, "/rooms", map[string]string{"type": "public"}, authHeader)
	if rec.Code != http.StatusOK {
		t.Fatalf("room create after close status = %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestEnsureIndexesBackfillsLegacyRoomsAndEnforcesUniqueParticipants(t *testing.T) {
	database := testkit.ConnectMongo(t)
	ctx := context.Background()
	if _, err := database.Collection("rooms").InsertMany(ctx, []interface{}{
		bson.M{"_id": "legacy-open", "participants": []bson.M{{"id": "legacy-user"}}},
		bson.M{"_id": "legacy-completed", "status": "completed", "participants": []bson.M{{"id": "completed-user"}}},
	}); err != nil {
		t.Fatalf("insert legacy rooms: %v", err)
	}
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes and migrate legacy rooms: %v", err)
	}

	var open, completed bson.M
	if err := database.Collection("rooms").FindOne(ctx, bson.M{"_id": "legacy-open"}).Decode(&open); err != nil {
		t.Fatalf("load legacy open room: %v", err)
	}
	if unfinished, ok := open["unfinished"].(bool); !ok || !unfinished {
		t.Fatalf("legacy open unfinished = %#v, want true", open["unfinished"])
	}
	if err := database.Collection("rooms").FindOne(ctx, bson.M{"_id": "legacy-completed"}).Decode(&completed); err != nil {
		t.Fatalf("load legacy completed room: %v", err)
	}
	if unfinished, ok := completed["unfinished"].(bool); !ok || unfinished {
		t.Fatalf("legacy completed unfinished = %#v, want false", completed["unfinished"])
	}

	_, err := database.Collection("rooms").InsertOne(ctx, bson.M{
		"_id":          "duplicate-legacy-style",
		"participants": []bson.M{{"id": "legacy-user"}},
	})
	if !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("legacy-style duplicate insert error = %v, want duplicate-key error", err)
	}
}

func TestUnfinishedRoomIndexSerializesConcurrentClaims(t *testing.T) {
	database := testkit.ConnectMongo(t)
	if err := db.EnsureIndexes(); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}

	var wait sync.WaitGroup
	results := make(chan error, 2)
	for _, roomID := range []string{"concurrent-room-a", "concurrent-room-b"} {
		wait.Add(1)
		go func(roomID string) {
			defer wait.Done()
			_, err := database.Collection("rooms").InsertOne(context.Background(), bson.M{
				"_id":          roomID,
				"unfinished":   true,
				"participants": []bson.M{{"id": "concurrent-user"}},
			})
			results <- err
		}(roomID)
	}
	wait.Wait()
	close(results)

	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case mongo.IsDuplicateKeyError(err):
			conflicts++
		default:
			t.Fatalf("concurrent room insert: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent claims successes=%d conflicts=%d, want 1 each", successes, conflicts)
	}
}

func assertTokenSubject(t *testing.T, token, email string) {
	t.Helper()
	if token == "" {
		t.Fatal("expected an access token")
	}
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(token *jwt.Token) (any, error) {
		return []byte(testkit.JWTSecret), nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("parse access token: %v", err)
	}
	if claims["sub"] != email {
		t.Fatalf("sub = %#v, want %s", claims["sub"], email)
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		t.Fatalf("exp claim: %v", err)
	}
	until := time.Until(exp.Time)
	if until < 50*time.Minute || until > 70*time.Minute {
		t.Fatalf("token expires in %s, want about 60 minutes", until)
	}
}
