package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"arguehub/config"
	"arguehub/db"
	"arguehub/models"
	"arguehub/rating"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const (
	defaultFallbackRating     = 1200.0
	defaultFallbackRD         = 350.0
	defaultFallbackVolatility = 0.06
)

var (
	ratingSystemMu sync.Mutex
	ratingSystem   *rating.Glicko2
)

func InitRatingService(cfg *config.Config) {
	ratingSystemMu.Lock()
	defer ratingSystemMu.Unlock()
	ratingSystem = rating.New(nil)
}

func GetRatingSystem() *rating.Glicko2 {
	return ensureRatingSystem()
}

func ensureRatingSystem() *rating.Glicko2 {
	ratingSystemMu.Lock()
	defer ratingSystemMu.Unlock()
	if ratingSystem == nil {
		ratingSystem = rating.New(nil)
	}
	return ratingSystem
}

type playerRatingUpdate struct {
	user      models.User
	preRating float64
	preRD     float64
	player    *rating.Player
}

// UpdateRatings updates ratings after a 1v1 debate.
func UpdateRatings(userID, opponentID primitive.ObjectID, outcome float64, debateTime time.Time) (*models.Debate, *models.Debate, error) {
	user, err := getUserByID(userID)
	if err != nil {
		return nil, nil, err
	}

	opponent, err := getUserByID(opponentID)
	if err != nil {
		return nil, nil, err
	}

	forRecords, againstRecords, err := UpdateTeamRatings(
		context.Background(),
		[]models.User{*user},
		[]models.User{*opponent},
		outcome,
		debateTime,
	)
	if err != nil {
		return nil, nil, err
	}
	return forRecords[0], againstRecords[0], nil
}

// UpdateTeamRatings updates Glicko-2 ratings for every participant on both sides
// against a composite opponent representing the opposing side's average strength.
func UpdateTeamRatings(
	ctx context.Context,
	forUsers, againstUsers []models.User,
	outcomeFor float64,
	debateTime time.Time,
) ([]*models.Debate, []*models.Debate, error) {
	if len(forUsers) == 0 || len(againstUsers) == 0 {
		return nil, nil, errors.New("both sides must have at least one participant to update ratings")
	}

	rs := ensureRatingSystem()
	forUpdates, againstUpdates := computeTeamMatchRatings(rs, forUsers, againstUsers, outcomeFor, debateTime)

	for _, upd := range append(append([]playerRatingUpdate{}, forUpdates...), againstUpdates...) {
		if err := updateUserRating(ctx, upd.user.ID, upd.player); err != nil {
			return nil, nil, err
		}
	}

	forRecords := buildDebateRecords(forUpdates, againstUsers[0], debateTime)
	againstRecords := buildDebateRecords(againstUpdates, forUsers[0], debateTime)

	notifyRatingIncreases(append(append([]playerRatingUpdate{}, forUpdates...), againstUpdates...))

	return forRecords, againstRecords, nil
}

func computeTeamMatchRatings(
	rs *rating.Glicko2,
	forUsers, againstUsers []models.User,
	outcomeFor float64,
	debateTime time.Time,
) ([]playerRatingUpdate, []playerRatingUpdate) {
	forComposite := buildCompositeTeamPlayer(rs, forUsers, debateTime)
	againstComposite := buildCompositeTeamPlayer(rs, againstUsers, debateTime)

	forUpdates := rateSideAgainstComposite(rs, forUsers, againstComposite, outcomeFor, debateTime)
	againstUpdates := rateSideAgainstComposite(rs, againstUsers, forComposite, 1.0-outcomeFor, debateTime)
	return forUpdates, againstUpdates
}

func rateSideAgainstComposite(
	rs *rating.Glicko2,
	users []models.User,
	oppComposite rating.Player,
	outcome float64,
	debateTime time.Time,
) []playerRatingUpdate {
	updates := make([]playerRatingUpdate, 0, len(users))
	for _, user := range users {
		player := playerFromUser(user, rs)
		preRating := player.Rating
		preRD := player.RD

		opp := oppComposite
		rs.UpdateMatch(player, &opp, outcome, debateTime)
		sanitizePlayerStats(player, preRating, preRD)
		sanitizePlayerMetrics(rs, player)

		updates = append(updates, playerRatingUpdate{
			user:      user,
			preRating: preRating,
			preRD:     preRD,
			player:    player,
		})
	}
	return updates
}

func buildCompositeTeamPlayer(rs *rating.Glicko2, users []models.User, debateTime time.Time) rating.Player {
	var sumRating, sumRD, sumVol float64
	for _, user := range users {
		p := playerFromUser(user, rs)
		if !p.LastUpdate.IsZero() && rs.Config.RatingPeriodSec > 0 {
			periods := debateTime.Sub(p.LastUpdate).Seconds() / rs.Config.RatingPeriodSec
			if periods > 0 {
				rdSq := p.RD * p.RD
				volSq := p.Volatility * p.Volatility
				p.RD = math.Min(math.Sqrt(rdSq+volSq*periods), rs.Config.MaxRD)
			}
		}
		sumRating += p.Rating
		sumRD += p.RD
		sumVol += p.Volatility
	}

	count := float64(len(users))
	return rating.Player{
		Rating:     sumRating / count,
		RD:         sumRD / count,
		Volatility: sumVol / count,
		LastUpdate: debateTime,
	}
}

func playerFromUser(user models.User, rs *rating.Glicko2) *rating.Player {
	initialRD := defaultFallbackRD
	initialVol := defaultFallbackVolatility
	if rs != nil && rs.Config != nil {
		if rs.Config.InitialRD > 0 {
			initialRD = rs.Config.InitialRD
		}
		if rs.Config.InitialVol > 0 {
			initialVol = rs.Config.InitialVol
		}
	}

	r := user.Rating
	if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) {
		r = defaultFallbackRating
	}
	rd := user.RD
	if rd <= 0 || math.IsNaN(rd) || math.IsInf(rd, 0) {
		rd = initialRD
	}
	vol := user.Volatility
	if vol <= 0 || math.IsNaN(vol) || math.IsInf(vol, 0) {
		vol = initialVol
	}

	return &rating.Player{
		Rating:     r,
		RD:         rd,
		Volatility: vol,
		LastUpdate: user.LastRatingUpdate,
	}
}

func sanitizePlayerMetrics(rs *rating.Glicko2, player *rating.Player) {
	initialRating := defaultFallbackRating
	initialRD := defaultFallbackRD
	initialVol := defaultFallbackVolatility
	if rs != nil && rs.Config != nil {
		initialRating = rs.Config.InitialRating
		initialRD = rs.Config.InitialRD
		initialVol = rs.Config.InitialVol
	}

	if math.IsNaN(player.Rating) || math.IsInf(player.Rating, 0) {
		player.Rating = initialRating
	}
	if math.IsNaN(player.RD) || math.IsInf(player.RD, 0) || player.RD <= 0 {
		player.RD = initialRD
	}
	if math.IsNaN(player.Volatility) || math.IsInf(player.Volatility, 0) || player.Volatility <= 0 {
		player.Volatility = initialVol
	}
}

func buildDebateRecords(updates []playerRatingUpdate, opponentRep models.User, debateTime time.Time) []*models.Debate {
	records := make([]*models.Debate, 0, len(updates))
	for _, upd := range updates {
		records = append(records, &models.Debate{
			UserID:        upd.user.ID,
			Email:         upd.user.Email,
			OpponentID:    opponentRep.ID,
			OpponentEmail: opponentRep.Email,
			Date:          debateTime,
			PreRating:     upd.preRating,
			PreRD:         upd.preRD,
			PostRating:    upd.player.Rating,
			PostRD:        upd.player.RD,
			RatingChange:  sanitizeFloatMetric(upd.player.Rating - upd.preRating),
			RDChange:      sanitizeFloatMetric(upd.player.RD - upd.preRD),
		})
	}
	return records
}

func notifyRatingIncreases(updates []playerRatingUpdate) {
	type pendingNotice struct {
		userID primitive.ObjectID
		gain   float64
	}
	var notices []pendingNotice
	for _, upd := range updates {
		if upd.player.Rating > upd.preRating {
			notices = append(notices, pendingNotice{
				userID: upd.user.ID,
				gain:   upd.player.Rating - upd.preRating,
			})
		}
	}
	if len(notices) == 0 {
		return
	}
	go func() {
		for _, n := range notices {
			_ = CreateNotification(
				n.userID,
				models.NotificationTypeLeaderboard,
				"Rating Increased",
				fmt.Sprintf("Your rating increased by %.1f points!", n.gain),
				"/leaderboard",
			)
		}
	}()
}

// SyncTeamAverageElo refreshes each member's stored Elo from the users collection
// and recalculates averageElo for the given teams.
func SyncTeamAverageElo(ctx context.Context, teamIDs ...primitive.ObjectID) error {
	if db.MongoDatabase == nil {
		return errors.New("database is not initialized")
	}

	teamsCollection := db.MongoDatabase.Collection("teams")
	usersCollection := db.MongoDatabase.Collection("users")
	seen := make(map[primitive.ObjectID]struct{}, len(teamIDs))

	for _, teamID := range teamIDs {
		if teamID.IsZero() {
			continue
		}
		if _, exists := seen[teamID]; exists {
			continue
		}
		seen[teamID] = struct{}{}

		var team models.Team
		err := teamsCollection.FindOne(ctx, bson.M{"_id": teamID}).Decode(&team)
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}
		if err != nil {
			return fmt.Errorf("failed to load team %s: %w", teamID.Hex(), err)
		}

		if len(team.Members) == 0 {
			if _, err := teamsCollection.UpdateByID(ctx, teamID, bson.M{
				"$set": bson.M{"averageElo": 0.0, "updatedAt": time.Now()},
			}); err != nil {
				return fmt.Errorf("failed to reset average Elo for team %s: %w", teamID.Hex(), err)
			}
			continue
		}

		userIDs := make([]primitive.ObjectID, 0, len(team.Members))
		for _, member := range team.Members {
			if !member.UserID.IsZero() {
				userIDs = append(userIDs, member.UserID)
			}
		}

		ratingsByID := make(map[primitive.ObjectID]float64, len(userIDs))
		if len(userIDs) > 0 {
			cursor, err := usersCollection.Find(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
			if err != nil {
				return fmt.Errorf("failed to load ratings for team %s: %w", teamID.Hex(), err)
			}
			var users []struct {
				ID     primitive.ObjectID `bson:"_id"`
				Rating float64            `bson:"rating"`
			}
			decodeErr := cursor.All(ctx, &users)
			_ = cursor.Close(ctx)
			if decodeErr != nil {
				return fmt.Errorf("failed to decode ratings for team %s: %w", teamID.Hex(), decodeErr)
			}
			for _, u := range users {
				ratingsByID[u.ID] = u.Rating
			}
		}

		for i := range team.Members {
			if r, ok := ratingsByID[team.Members[i].UserID]; ok && r > 0 {
				team.Members[i].Elo = r
			}
		}
		avgElo := computeAverageMemberElo(team.Members)

		if _, err := teamsCollection.UpdateByID(ctx, teamID, bson.M{
			"$set": bson.M{
				"members":    team.Members,
				"averageElo": avgElo,
				"updatedAt":  time.Now(),
			},
		}); err != nil {
			return fmt.Errorf("failed to update average Elo for team %s: %w", teamID.Hex(), err)
		}
	}

	return nil
}

func computeAverageMemberElo(members []models.TeamMember) float64 {
	if len(members) == 0 {
		return 0
	}
	total := 0.0
	for _, m := range members {
		total += m.Elo
	}
	return total / float64(len(members))
}

func sanitizeFloatMetric(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

func getUserByID(id primitive.ObjectID) (*models.User, error) {
	var user models.User
	collection := db.MongoDatabase.Collection("users")
	err := collection.FindOne(context.Background(), bson.M{"_id": id}).Decode(&user)
	return &user, err
}

func updateUserRating(ctx context.Context, id primitive.ObjectID, player *rating.Player) error {
	collection := db.MongoDatabase.Collection("users")
	sanitizePlayerStats(player, defaultFallbackRating, defaultFallbackRD)
	update := bson.M{
		"$set": bson.M{
			"rating":           player.Rating,
			"rd":               player.RD,
			"volatility":       player.Volatility,
			"lastRatingUpdate": player.LastUpdate,
		},
	}
	_, err := collection.UpdateByID(ctx, id, update)
	return err
}

func sanitizePlayerStats(player *rating.Player, fallbackRating, fallbackRD float64) {
	if math.IsNaN(player.Rating) || math.IsInf(player.Rating, 0) {
		player.Rating = fallbackRating
	}
	if math.IsNaN(player.RD) || math.IsInf(player.RD, 0) {
		player.RD = fallbackRD
	}
	if math.IsNaN(player.Volatility) || math.IsInf(player.Volatility, 0) || player.Volatility <= 0 {
		player.Volatility = defaultFallbackVolatility
	}
	if player.LastUpdate.IsZero() {
		player.LastUpdate = time.Now()
	}
}
