package services

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"arguehub/internal/testkit"
	"arguehub/models"
	"arguehub/rating"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestComputeTeamMatchRatingsUpdatesAllParticipants(t *testing.T) {
	rs := rating.New(nil)
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

	forUsers := []models.User{
		{ID: primitive.NewObjectID(), Email: "for1@example.com", Rating: 1200, RD: 350, Volatility: 0.06, LastRatingUpdate: now},
		{ID: primitive.NewObjectID(), Email: "for2@example.com", Rating: 1400, RD: 350, Volatility: 0.06, LastRatingUpdate: now},
	}
	againstUsers := []models.User{
		{ID: primitive.NewObjectID(), Email: "against1@example.com", Rating: 1300, RD: 350, Volatility: 0.06, LastRatingUpdate: now},
		{ID: primitive.NewObjectID(), Email: "against2@example.com", Rating: 1300, RD: 350, Volatility: 0.06, LastRatingUpdate: now},
	}

	forUpdates, againstUpdates := computeTeamMatchRatings(rs, forUsers, againstUsers, 1.0, now)
	if len(forUpdates) != 2 || len(againstUpdates) != 2 {
		t.Fatalf("unexpected update counts: for=%d against=%d", len(forUpdates), len(againstUpdates))
	}

	for _, upd := range forUpdates {
		if upd.player.Rating <= upd.preRating {
			t.Errorf("winning teammate %s rating did not increase: pre=%v post=%v", upd.user.Email, upd.preRating, upd.player.Rating)
		}
	}
	for _, upd := range againstUpdates {
		if upd.player.Rating >= upd.preRating {
			t.Errorf("losing teammate %s rating did not decrease: pre=%v post=%v", upd.user.Email, upd.preRating, upd.player.Rating)
		}
	}

	gainLow := forUpdates[0].player.Rating - forUpdates[0].preRating
	gainHigh := forUpdates[1].player.Rating - forUpdates[1].preRating
	if gainLow <= gainHigh {
		t.Errorf("expected lower-rated winner to gain more than higher-rated winner: low=%v high=%v", gainLow, gainHigh)
	}
}

func TestComputeTeamMatchRatingsMatchesOneVsOne(t *testing.T) {
	rs := rating.New(nil)
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	prev := now.Add(-48 * time.Hour)

	u1 := models.User{ID: primitive.NewObjectID(), Email: "a@example.com", Rating: 1320, RD: 210, Volatility: 0.06, LastRatingUpdate: prev}
	u2 := models.User{ID: primitive.NewObjectID(), Email: "b@example.com", Rating: 1280, RD: 180, Volatility: 0.06, LastRatingUpdate: prev}

	forUpdates, againstUpdates := computeTeamMatchRatings(rs, []models.User{u1}, []models.User{u2}, 1.0, now)

	p1 := &rating.Player{Rating: u1.Rating, RD: u1.RD, Volatility: u1.Volatility, LastUpdate: u1.LastRatingUpdate}
	p2 := &rating.Player{Rating: u2.Rating, RD: u2.RD, Volatility: u2.Volatility, LastUpdate: u2.LastRatingUpdate}
	rs.UpdateMatch(p1, p2, 1.0, now)

	if math.Abs(forUpdates[0].player.Rating-p1.Rating) > 1e-9 {
		t.Errorf("for rating = %v, want %v", forUpdates[0].player.Rating, p1.Rating)
	}
	if math.Abs(againstUpdates[0].player.Rating-p2.Rating) > 1e-9 {
		t.Errorf("against rating = %v, want %v", againstUpdates[0].player.Rating, p2.Rating)
	}
}

func TestComputeAverageMemberEloAndSideSummary(t *testing.T) {
	if got := computeAverageMemberElo(nil); got != 0 {
		t.Fatalf("empty team average = %v, want 0", got)
	}
	members := []models.TeamMember{
		{Elo: 1200},
		{Elo: 1350},
		{Elo: 1500},
	}
	if got := computeAverageMemberElo(members); math.Abs(got-1350) > 1e-9 {
		t.Fatalf("3-member team average = %v, want 1350", got)
	}

	summary := summarizeSideRating([]*models.Debate{
		{PostRating: 1240, RatingChange: 40},
		{PostRating: 1320, RatingChange: 20},
	})
	if math.Abs(summary["rating"]-1280) > 1e-9 || math.Abs(summary["change"]-30) > 1e-9 {
		t.Fatalf("unexpected side summary: %v", summary)
	}
}

func TestComputeNextStreak(t *testing.T) {
	now := time.Date(2026, 5, 10, 14, 0, 0, 0, time.UTC)

	tests := []struct {
		name          string
		lastActivity  time.Time
		currentStreak int
		want          int
	}{
		{name: "first activity", lastActivity: time.Time{}, currentStreak: 0, want: 1},
		{name: "same utc day keeps streak", lastActivity: time.Date(2026, 5, 10, 2, 0, 0, 0, time.UTC), currentStreak: 3, want: 3},
		{name: "same utc day repairs zero streak", lastActivity: time.Date(2026, 5, 10, 2, 0, 0, 0, time.UTC), currentStreak: 0, want: 1},
		{name: "consecutive utc day increments", lastActivity: time.Date(2026, 5, 9, 23, 30, 0, 0, time.UTC), currentStreak: 4, want: 5},
		{name: "missed day resets to 1", lastActivity: time.Date(2026, 5, 8, 12, 0, 0, 0, time.UTC), currentStreak: 6, want: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ComputeNextStreak(tc.lastActivity, now, tc.currentStreak); got != tc.want {
				t.Errorf("ComputeNextStreak() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDebateScoreReward(t *testing.T) {
	cases := []struct {
		result     string
		wantPoints int
		wantAction string
	}{
		{"win", 50, "debate_win"},
		{"loss", 10, "debate_loss"},
		{"draw", 25, "debate_complete"},
		{"unknown", 10, "debate_complete"},
	}
	for _, tc := range cases {
		pts, action := DebateScoreReward(tc.result)
		if pts != tc.wantPoints || action != tc.wantAction {
			t.Errorf("DebateScoreReward(%q) = (%d, %q), want (%d, %q)", tc.result, pts, action, tc.wantPoints, tc.wantAction)
		}
	}
}

func TestFinalizeJudgedTeamDebateUpdatesAllParticipantsAndTeams(t *testing.T) {
	database := testkit.ConnectMongo(t)
	InitRatingService(nil)

	var eventsMu sync.Mutex
	var events []models.GamificationEvent
	RegisterGamificationBroadcaster(func(ev models.GamificationEvent) {
		eventsMu.Lock()
		events = append(events, ev)
		eventsMu.Unlock()
	})
	t.Cleanup(func() {
		RegisterGamificationBroadcaster(nil)
	})

	ctx := context.Background()
	now := time.Now().UTC()
	yesterday := now.Add(-24 * time.Hour)

	for1 := models.User{
		ID:               primitive.NewObjectID(),
		Email:            "for1@example.com",
		DisplayName:      "ForOne",
		Rating:           1200,
		RD:               350,
		Volatility:       0.06,
		LastRatingUpdate: yesterday,
		Score:            0,
		CurrentStreak:    0,
		Badges:           []string{},
	}
	for2 := models.User{
		ID:               primitive.NewObjectID(),
		Email:            "for2@example.com",
		DisplayName:      "ForTwo",
		Rating:           1250,
		RD:               350,
		Volatility:       0.06,
		LastRatingUpdate: yesterday,
		Score:            460,
		CurrentStreak:    4,
		LastActivityDate: yesterday,
		Badges:           []string{"Novice"},
	}
	against1 := models.User{
		ID:               primitive.NewObjectID(),
		Email:            "against1@example.com",
		DisplayName:      "AgainstOne",
		Rating:           1200,
		RD:               350,
		Volatility:       0.06,
		LastRatingUpdate: yesterday,
		Score:            0,
		CurrentStreak:    0,
		Badges:           []string{},
	}
	against2 := models.User{
		ID:               primitive.NewObjectID(),
		Email:            "against2@example.com",
		DisplayName:      "AgainstTwo",
		Rating:           1250,
		RD:               350,
		Volatility:       0.06,
		LastRatingUpdate: yesterday,
		Score:            20,
		CurrentStreak:    2,
		LastActivityDate: yesterday,
		Badges:           []string{"Novice"},
	}

	allUsers := []interface{}{for1, for2, against1, against2}
	if _, err := database.Collection("users").InsertMany(ctx, allUsers); err != nil {
		t.Fatalf("insert users: %v", err)
	}

	team1ID := primitive.NewObjectID()
	team2ID := primitive.NewObjectID()
	team1 := models.Team{
		ID:        team1ID,
		Name:      "Team Alpha",
		Code:      "ALPHA1",
		CaptainID: for1.ID,
		Members: []models.TeamMember{
			{UserID: for1.ID, Email: for1.Email, DisplayName: for1.DisplayName, Elo: for1.Rating},
			{UserID: for2.ID, Email: for2.Email, DisplayName: for2.DisplayName, Elo: for2.Rating},
		},
		MaxSize:    2,
		AverageElo: 1225,
	}
	team2 := models.Team{
		ID:        team2ID,
		Name:      "Team Beta",
		Code:      "BETA02",
		CaptainID: against1.ID,
		Members: []models.TeamMember{
			{UserID: against1.ID, Email: against1.Email, DisplayName: against1.DisplayName, Elo: against1.Rating},
			{UserID: against2.ID, Email: against2.Email, DisplayName: against2.DisplayName, Elo: against2.Rating},
		},
		MaxSize:    2,
		AverageElo: 1225,
	}
	if _, err := database.Collection("teams").InsertMany(ctx, []interface{}{team1, team2}); err != nil {
		t.Fatalf("insert teams: %v", err)
	}

	teamDebate := &models.TeamDebate{
		ID:           primitive.NewObjectID(),
		Team1ID:      team1ID,
		Team2ID:      team2ID,
		Team1Name:    team1.Name,
		Team2Name:    team2.Name,
		Team1Members: team1.Members,
		Team2Members: team2.Members,
		Participants: []models.TeamDebateParticipant{
			{Email: for1.Email, Role: "for"},
			{Email: for2.Email, Role: "for"},
			{Email: against1.Email, Role: "against"},
			{Email: against2.Email, Role: "against"},
		},
		Topic:        "Should cities ban private cars?",
		Team1Stance:  "for",
		Team2Stance:  "against",
		Status:       "finished",
		CurrentPhase: "finished",
	}

	normalizedResult, err := normalizeJudgeResult(validJudgeResult)
	if err != nil {
		t.Fatalf("normalizeJudgeResult: %v", err)
	}

	forSub := models.DebateTranscript{
		RoomID:      teamDebate.ID.Hex(),
		Role:        "for",
		Email:       for1.Email,
		Transcripts: map[string]string{"openingFor": "For opening"},
	}
	againstSub := models.DebateTranscript{
		RoomID:      teamDebate.ID.Hex(),
		Role:        "against",
		Email:       against1.Email,
		Transcripts: map[string]string{"openingAgainst": "Against opening"},
	}

	ratingSummary, err := finalizeJudgedDebate(ctx, teamDebate.ID.Hex(), teamDebate, forSub, againstSub, teamDebate.Topic, normalizedResult)
	if err != nil {
		t.Fatalf("finalizeJudgedDebate() error = %v", err)
	}
	if ratingSummary == nil {
		t.Fatal("expected non-nil ratingSummary")
	}

	// Verify all 4 participants received debate history in debates collection.
	debateCount, err := database.Collection("debates").CountDocuments(ctx, bson.M{"topic": teamDebate.Topic})
	if err != nil {
		t.Fatalf("count debates: %v", err)
	}
	if debateCount != 4 {
		t.Fatalf("debates count = %d, want 4", debateCount)
	}

	// Verify all 4 participants received saved transcripts.
	transcriptCount, err := database.Collection("saved_debate_transcripts").CountDocuments(ctx, bson.M{"topic": teamDebate.Topic})
	if err != nil {
		t.Fatalf("count saved transcripts: %v", err)
	}
	if transcriptCount != 4 {
		t.Fatalf("saved_debate_transcripts count = %d, want 4", transcriptCount)
	}

	// Verify all 4 participants received score updates.
	scoreUpdateCount, err := database.Collection("score_updates").CountDocuments(ctx, bson.M{})
	if err != nil {
		t.Fatalf("count score_updates: %v", err)
	}
	if scoreUpdateCount != 4 {
		t.Fatalf("score_updates count = %d, want 4", scoreUpdateCount)
	}

	// Verify individual user Elo, score, streak, activity timestamp, and badges.
	loadUser := func(id primitive.ObjectID) models.User {
		t.Helper()
		var u models.User
		if err := database.Collection("users").FindOne(ctx, bson.M{"_id": id}).Decode(&u); err != nil {
			t.Fatalf("load user %s: %v", id.Hex(), err)
		}
		return u
	}

	gotFor1 := loadUser(for1.ID)
	gotFor2 := loadUser(for2.ID)
	gotAgainst1 := loadUser(against1.ID)
	gotAgainst2 := loadUser(against2.ID)

	if gotFor1.Rating <= for1.Rating || gotFor2.Rating <= for2.Rating {
		t.Errorf("expected winning team ratings to increase: for1=%v->%v, for2=%v->%v", for1.Rating, gotFor1.Rating, for2.Rating, gotFor2.Rating)
	}
	if gotAgainst1.Rating >= against1.Rating || gotAgainst2.Rating >= against2.Rating {
		t.Errorf("expected losing team ratings to decrease: against1=%v->%v, against2=%v->%v", against1.Rating, gotAgainst1.Rating, against2.Rating, gotAgainst2.Rating)
	}

	if gotFor1.Score != 50 || gotFor2.Score != 510 || gotAgainst1.Score != 10 || gotAgainst2.Score != 30 {
		t.Errorf("unexpected scores: for1=%d for2=%d against1=%d against2=%d", gotFor1.Score, gotFor2.Score, gotAgainst1.Score, gotAgainst2.Score)
	}
	if gotFor1.CurrentStreak != 1 || gotFor2.CurrentStreak != 5 || gotAgainst1.CurrentStreak != 1 || gotAgainst2.CurrentStreak != 3 {
		t.Errorf("unexpected streaks: for1=%d for2=%d against1=%d against2=%d", gotFor1.CurrentStreak, gotFor2.CurrentStreak, gotAgainst1.CurrentStreak, gotAgainst2.CurrentStreak)
	}
	for _, u := range []models.User{gotFor1, gotFor2, gotAgainst1, gotAgainst2} {
		if u.LastActivityDate.IsZero() {
			t.Errorf("expected LastActivityDate to be updated for %s", u.Email)
		}
	}

	assertHasBadges := func(u models.User, want ...string) {
		t.Helper()
		have := make(map[string]bool, len(u.Badges))
		for _, b := range u.Badges {
			have[b] = true
		}
		for _, w := range want {
			if !have[w] {
				t.Errorf("user %s missing badge %q (has %v)", u.Email, w, u.Badges)
			}
		}
	}
	assertHasBadges(gotFor1, "FirstWin", "Novice")
	assertHasBadges(gotFor2, "FirstWin", "Novice", "Streak5", "FactMaster")
	assertHasBadges(gotAgainst1, "Novice")

	// Verify both teams' AverageElo and member Elo fields were recalculated.
	var gotTeam1, gotTeam2 models.Team
	if err := database.Collection("teams").FindOne(ctx, bson.M{"_id": team1ID}).Decode(&gotTeam1); err != nil {
		t.Fatalf("load team1: %v", err)
	}
	if err := database.Collection("teams").FindOne(ctx, bson.M{"_id": team2ID}).Decode(&gotTeam2); err != nil {
		t.Fatalf("load team2: %v", err)
	}

	wantTeam1Avg := (gotFor1.Rating + gotFor2.Rating) / 2
	wantTeam2Avg := (gotAgainst1.Rating + gotAgainst2.Rating) / 2
	if math.Abs(gotTeam1.AverageElo-wantTeam1Avg) > 1e-6 {
		t.Errorf("team1 AverageElo = %v, want %v", gotTeam1.AverageElo, wantTeam1Avg)
	}
	if math.Abs(gotTeam2.AverageElo-wantTeam2Avg) > 1e-6 {
		t.Errorf("team2 AverageElo = %v, want %v", gotTeam2.AverageElo, wantTeam2Avg)
	}

	eventsMu.Lock()
	scoreEvents := 0
	for _, ev := range events {
		if ev.Type == "score_updated" {
			scoreEvents++
		}
	}
	eventsMu.Unlock()
	if scoreEvents != 4 {
		t.Errorf("score_updated broadcast count = %d, want 4", scoreEvents)
	}
}

func TestFinalizeJudgedTeamDebate3v3Draw(t *testing.T) {
	database := testkit.ConnectMongo(t)
	InitRatingService(nil)
	ctx := context.Background()

	makeUser := func(email string) models.User {
		return models.User{
			ID:               primitive.NewObjectID(),
			Email:            email,
			DisplayName:      strings.Split(email, "@")[0],
			Rating:           1200,
			RD:               350,
			Volatility:       0.06,
			LastRatingUpdate: time.Now().UTC(),
		}
	}

	forUsers := []models.User{makeUser("f1@test.com"), makeUser("f2@test.com"), makeUser("f3@test.com")}
	againstUsers := []models.User{makeUser("a1@test.com"), makeUser("a2@test.com"), makeUser("a3@test.com")}
	var userDocs []interface{}
	var team1Members, team2Members []models.TeamMember
	var participants []models.TeamDebateParticipant
	for _, u := range forUsers {
		userDocs = append(userDocs, u)
		team1Members = append(team1Members, models.TeamMember{UserID: u.ID, Email: u.Email, Elo: u.Rating})
		participants = append(participants, models.TeamDebateParticipant{Email: u.Email, Role: "for"})
	}
	for _, u := range againstUsers {
		userDocs = append(userDocs, u)
		team2Members = append(team2Members, models.TeamMember{UserID: u.ID, Email: u.Email, Elo: u.Rating})
		participants = append(participants, models.TeamDebateParticipant{Email: u.Email, Role: "against"})
	}
	if _, err := database.Collection("users").InsertMany(ctx, userDocs); err != nil {
		t.Fatalf("insert users: %v", err)
	}

	team1ID := primitive.NewObjectID()
	team2ID := primitive.NewObjectID()
	if _, err := database.Collection("teams").InsertMany(ctx, []interface{}{
		models.Team{ID: team1ID, Name: "ThreeA", Code: "THREEA", CaptainID: forUsers[0].ID, Members: team1Members, MaxSize: 4, AverageElo: 1200},
		models.Team{ID: team2ID, Name: "ThreeB", Code: "THREEB", CaptainID: againstUsers[0].ID, Members: team2Members, MaxSize: 4, AverageElo: 1200},
	}); err != nil {
		t.Fatalf("insert teams: %v", err)
	}

	drawResult := strings.Replace(validJudgeResult, `"winner": "for"`, `"winner": "draw"`, 1)
	normalized, err := normalizeJudgeResult(drawResult)
	if err != nil {
		t.Fatalf("normalizeJudgeResult: %v", err)
	}

	debate := &models.TeamDebate{
		ID:           primitive.NewObjectID(),
		Team1ID:      team1ID,
		Team2ID:      team2ID,
		Team1Members: team1Members,
		Team2Members: team2Members,
		Participants: participants,
		Topic:        "3v3 Draw Topic",
		Team1Stance:  "for",
		Team2Stance:  "against",
		Status:       "finished",
		CurrentPhase: "finished",
	}

	forSub := models.DebateTranscript{RoomID: debate.ID.Hex(), Role: "for", Email: forUsers[0].Email, Transcripts: map[string]string{"openingFor": "For"}}
	againstSub := models.DebateTranscript{RoomID: debate.ID.Hex(), Role: "against", Email: againstUsers[0].Email, Transcripts: map[string]string{"openingAgainst": "Against"}}

	if _, err := finalizeJudgedDebate(ctx, debate.ID.Hex(), debate, forSub, againstSub, debate.Topic, normalized); err != nil {
		t.Fatalf("finalizeJudgedDebate() error = %v", err)
	}

	debateCount, err := database.Collection("debates").CountDocuments(ctx, bson.M{"topic": debate.Topic})
	if err != nil {
		t.Fatalf("count debates: %v", err)
	}
	if debateCount != 6 {
		t.Fatalf("3v3 debates count = %d, want 6", debateCount)
	}

	for _, u := range append(forUsers, againstUsers...) {
		var got models.User
		if err := database.Collection("users").FindOne(ctx, bson.M{"_id": u.ID}).Decode(&got); err != nil {
			t.Fatalf("load user %s: %v", u.Email, err)
		}
		if got.Score != 25 {
			t.Errorf("draw score for %s = %d, want 25", u.Email, got.Score)
		}
		if got.CurrentStreak != 1 {
			t.Errorf("streak for %s = %d, want 1", u.Email, got.CurrentStreak)
		}
	}
}
