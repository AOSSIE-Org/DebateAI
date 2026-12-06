package db

import (
	"arguehub/models"
	"context"
	"fmt"
	"log"
	"net/url"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var MongoClient *mongo.Client
var MongoDatabase *mongo.Database
var DebateVsBotCollection *mongo.Collection
var TournamentCollection *mongo.Collection
var RedisClient *redis.Client

func GetCollection(collectionName string) *mongo.Collection {
	return MongoDatabase.Collection(collectionName)
}

func extractDBName(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return "test"
	}
	if u.Path != "" && u.Path != "/" {
		return u.Path[1:]
	}
	return "test"
}

func ConnectMongoDB(uri string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	clientOptions := options.Client().ApplyURI(uri)
	client, err := mongo.Connect(ctx, clientOptions)
	if err != nil {
		return fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	MongoClient = client
	dbName := extractDBName(uri)
	MongoDatabase = client.Database(dbName)
	DebateVsBotCollection = MongoDatabase.Collection("debates_vs_bot")
	TournamentCollection = MongoDatabase.Collection("tournaments")
	return nil
}

func EnsureIndexes() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	roomsCol := MongoDatabase.Collection("rooms")
	if _, err := roomsCol.UpdateMany(ctx,
		bson.M{"unfinished": bson.M{"$exists": false}, "status": "completed"},
		bson.M{"$set": bson.M{"unfinished": false}},
	); err != nil {
		return fmt.Errorf("failed to mark completed rooms: %w", err)
	}
	if _, err := roomsCol.UpdateMany(ctx,
		bson.M{"unfinished": bson.M{"$exists": false}},
		bson.M{"$set": bson.M{"unfinished": true}},
	); err != nil {
		return fmt.Errorf("failed to backfill unfinished rooms: %w", err)
	}
	roomIndex := mongo.IndexModel{
		Keys: bson.D{{Key: "participants.id", Value: 1}},
		Options: options.Index().
			SetUnique(true).
			SetName("unique_unfinished_room_participant").
			SetPartialFilterExpression(bson.M{"$or": bson.A{
				bson.M{"unfinished": true},
				bson.M{"unfinished": nil},
			}}),
	}
	if _, err := roomsCol.Indexes().CreateOne(ctx, roomIndex); err != nil {
		return fmt.Errorf("failed to create unfinished room participant index: %w", err)
	}

	usersCol := MongoDatabase.Collection("users")

	indexModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "displayName", Value: 1}},
		Options: options.Index().SetUnique(true).SetSparse(true).SetName("unique_displayName"),
	}

	_, err := usersCol.Indexes().CreateOne(ctx, indexModel)
	if err != nil {
		return fmt.Errorf("failed to create displayName index: %w", err)
	}
	log.Println("DisplayName unique index ensured")
	return nil
}

func SaveDebateVsBot(debate models.DebateVsBot) error {
	_, err := DebateVsBotCollection.InsertOne(context.Background(), debate)
	if err != nil {
		return err
	}
	return nil
}

func UpdateDebateVsBotOutcome(userId, outcome string) error {
	filter := bson.M{"userId": userId}
	update := bson.M{"$set": bson.M{"outcome": outcome}}
	_, err := DebateVsBotCollection.UpdateOne(context.Background(), filter, update, nil)
	if err != nil {
		return err
	}
	return nil
}

func GetLatestDebateVsBot(email string) (*models.DebateVsBot, error) {
	filter := bson.M{"email": email}
	opts := options.FindOne().SetSort(bson.M{"createdAt": -1})

	var debate models.DebateVsBot
	err := DebateVsBotCollection.FindOne(context.Background(), filter, opts).Decode(&debate)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("no debate found for user: %s", email)
		}
		return nil, err
	}
	return &debate, nil
}

func ConnectRedis(addr, password string, db int) error {
	RedisClient = redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := RedisClient.Ping(ctx).Result()
	if err != nil {
		return fmt.Errorf("failed to connect to Redis: %w", err)
	}

	log.Println("Connected to Redis")
	return nil
}
