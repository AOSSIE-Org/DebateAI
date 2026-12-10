package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"arguehub/models"
	"arguehub/services"
	"arguehub/utils"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestMain(m *testing.M) {
	// GetJWTSecret exits when the secret is unset, so seed a test baseline.
	utils.SetJWTSecret("controller-test-baseline-secret")
	code := m.Run()
	utils.SetJWTSecret("")
	os.Exit(code)
}

func TestSendDebateMessageDoesNotPersistWhenGeminiIsUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousSecret := utils.GetJWTSecret()
	t.Cleanup(func() {
		utils.SetJWTSecret(previousSecret)
	})
	utils.SetJWTSecret("debate-controller-test-secret")

	generationCalls := 0
	generateResponse := func(string, string, string, []models.Message, string, string, int) (string, error) {
		generationCalls++
		return "", services.ErrGeminiClientUnavailable
	}
	persistenceCalls := 0
	saveDebate := func(models.DebateVsBot) error {
		persistenceCalls++
		return nil
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "debater@example.com",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signedToken, err := token.SignedString([]byte("debate-controller-test-secret"))
	if err != nil {
		t.Fatalf("sign test token: %v", err)
	}

	router := gin.New()
	router.POST("/vsbot/debate", func(c *gin.Context) {
		sendDebateMessage(c, generateResponse, saveDebate)
	})
	body := `{"botName":"Casual Casey","botLevel":"Easy","topic":"Test topic","stance":"For","history":[{"sender":"User","text":"Opening point","phase":"Opening Statement"}]}`
	request := httptest.NewRequest(http.MethodPost, "/vsbot/debate", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+signedToken)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body: %s", recorder.Code, http.StatusServiceUnavailable, recorder.Body.String())
	}
	if generationCalls != 1 {
		t.Fatalf("generation calls = %d, want 1", generationCalls)
	}
	if persistenceCalls != 0 {
		t.Fatalf("persistence calls = %d, want 0 after generation failure", persistenceCalls)
	}
	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["error"] != "Unable to generate a bot response right now. Please try again." {
		t.Fatalf("error = %v, want safe generation error", response["error"])
	}
	if _, ok := response["response"]; ok {
		t.Fatalf("failed response unexpectedly contains bot content: %v", response["response"])
	}
}
