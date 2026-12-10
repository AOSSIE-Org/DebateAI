package services

import (
	"context"
	"errors"
	"testing"

	"arguehub/models"
)

func TestGenerateBotResponseClientUnavailable(t *testing.T) {
	originalClient := geminiClient
	geminiClient = nil
	t.Cleanup(func() {
		geminiClient = originalClient
	})

	response, err := GenerateBotResponse("Casual Casey", "Easy", "Test topic", nil, "For", "", 150)
	if !errors.Is(err, ErrGeminiClientUnavailable) {
		t.Fatalf("error = %v, want %v", err, ErrGeminiClientUnavailable)
	}
	if response != "" {
		t.Fatalf("response = %q, want empty response on error", response)
	}
}

func TestGenerateBotResponseGenerationFailure(t *testing.T) {
	generationErr := errors.New("upstream unavailable")
	response, err := generateBotResponseWithGenerator(
		"Casual Casey", "Easy", "Test topic", []models.Message{{Sender: "User", Text: "Opening point"}}, "For", "", 150,
		func(context.Context, string) (string, error) {
			return "", generationErr
		},
	)
	if !errors.Is(err, generationErr) {
		t.Fatalf("error = %v, want wrapped generation error %v", err, generationErr)
	}
	if response != "" {
		t.Fatalf("response = %q, want empty response on error", response)
	}
}

func TestGenerateBotResponseEmptyModelResponse(t *testing.T) {
	response, err := generateBotResponseWithGenerator(
		"Casual Casey", "Easy", "Test topic", nil, "For", "", 150,
		func(context.Context, string) (string, error) {
			return " \n\t", nil
		},
	)
	if err == nil {
		t.Fatal("expected an error for an empty model response")
	}
	if response != "" {
		t.Fatalf("response = %q, want empty response on error", response)
	}
}

func TestGenerateBotResponseSuccess(t *testing.T) {
	const generatedArgument = "AI governance can improve consistency by applying the same published standards to every decision."
	response, err := generateBotResponseWithGenerator(
		"Moderate Mike", "Medium", "Should AI governance be used?", nil, "For", "", 150,
		func(context.Context, string) (string, error) {
			return generatedArgument, nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected generation error: %v", err)
	}
	if response != generatedArgument {
		t.Fatalf("response = %q, want generated argument %q", response, generatedArgument)
	}
}
