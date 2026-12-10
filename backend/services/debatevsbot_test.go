package services

import (
	"context"
	"errors"
	"strings"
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

func TestNormalizeDebatePhase(t *testing.T) {
	tests := []struct {
		name      string
		phase     string
		wantPhase string
		wantOK    bool
	}{
		{name: "plural opening", phase: "Opening Statements", wantPhase: "Opening Statement", wantOK: true},
		{name: "singular opening", phase: "Opening Statement", wantPhase: "Opening Statement", wantOK: true},
		{name: "hyphenated cross examination", phase: "Cross-Examination", wantPhase: "Cross Examination", wantOK: true},
		{name: "unhyphenated cross examination", phase: "Cross Examination", wantPhase: "Cross Examination", wantOK: true},
		{name: "first rebuttal alias", phase: "First Rebuttal", wantPhase: "Cross Examination", wantOK: true},
		{name: "second rebuttal alias", phase: "Second Rebuttal", wantPhase: "Cross Examination", wantOK: true},
		{name: "plural closing", phase: "Closing Statements", wantPhase: "Closing Statement", wantOK: true},
		{name: "singular closing", phase: "Closing Statement", wantPhase: "Closing Statement", wantOK: true},
		{name: "case and whitespace variations", phase: "  cRoSs- \t Examination \n", wantPhase: "Cross Examination", wantOK: true},
		{name: "unknown phase", phase: "Practice Round", wantOK: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotPhase, gotOK := normalizeDebatePhase(test.phase)
			if gotPhase != test.wantPhase || gotOK != test.wantOK {
				t.Fatalf("normalizeDebatePhase(%q) = (%q, %t), want (%q, %t)", test.phase, gotPhase, gotOK, test.wantPhase, test.wantOK)
			}
		})
	}
}

func TestResolveDebatePhase(t *testing.T) {
	tests := []struct {
		name    string
		history []models.Message
		want    string
	}{
		{name: "initial empty history", want: "Opening Statement"},
		{
			name: "one message explicit later phase",
			history: []models.Message{
				{Sender: "User", Text: "Closing argument", Phase: "Closing Statements"},
			},
			want: "Closing Statement",
		},
		{
			name: "latest user phase takes precedence",
			history: []models.Message{
				{Sender: "User", Text: "Opening argument", Phase: "Opening Statements"},
				{Sender: "Bot", Text: "Bot opening", Phase: "Opening Statements"},
				{Sender: "User", Text: "Closing argument", Phase: "Closing Statements"},
			},
			want: "Closing Statement",
		},
		{
			name: "unknown phase is retained for generic handling",
			history: []models.Message{
				{Sender: "User", Text: "Point", Phase: "Practice Round"},
			},
			want: "Practice Round",
		},
		{
			name: "initial history without phase",
			history: []models.Message{
				{Sender: "User", Text: "Opening point"},
			},
			want: "Opening Statement",
		},
		{
			name: "multi-message history without phase",
			history: []models.Message{
				{Sender: "User", Text: "First point"},
				{Sender: "Bot", Text: "Reply"},
			},
			want: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveDebatePhase(test.history); got != test.want {
				t.Fatalf("resolveDebatePhase() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestConstructPromptUsesResolvedPhaseInstructions(t *testing.T) {
	bot := GetBotPersonality("Moderate Mike")
	multipleMessages := func(phase string) []models.Message {
		return []models.Message{
			{Sender: "User", Text: "Earlier point", Phase: "Opening Statements"},
			{Sender: "Bot", Text: "Earlier response", Phase: "Opening Statements"},
			{Sender: "User", Text: "Current point", Phase: phase},
		}
	}

	tests := []struct {
		name             string
		history          []models.Message
		wantInstruction  string
		wantPhaseLabel   string
		wantUserArgument string
	}{
		{
			name:            "initial empty history uses opening",
			history:         nil,
			wantInstruction: "Introduce the topic, clearly state your stance",
		},
		{
			name: "one-message opening responds to user argument",
			history: []models.Message{
				{Sender: "User", Text: "Public transit reduces traffic and household transport costs.", Phase: "Opening Statements"},
			},
			wantInstruction:  "Respond to the user’s opening statement by reinforcing your stance",
			wantPhaseLabel:   "Opening Statement",
			wantUserArgument: "Public transit reduces traffic and household transport costs.",
		},
		{
			name: "one-message explicit closing is not overridden",
			history: []models.Message{
				{Sender: "User", Text: "Closing argument", Phase: "Closing Statements"},
			},
			wantInstruction: "Summarize the key points from the debate, reinforce your stance",
			wantPhaseLabel:  "Closing Statement",
		},
		{
			name:            "opening with plural label",
			history:         multipleMessages("Opening Statements"),
			wantInstruction: "Respond to the user’s opening statement by reinforcing your stance",
			wantPhaseLabel:  "Opening Statement",
		},
		{
			name:            "opening with singular label",
			history:         multipleMessages("Opening Statement"),
			wantInstruction: "Respond to the user’s opening statement by reinforcing your stance",
			wantPhaseLabel:  "Opening Statement",
		},
		{
			name:            "cross examination with frontend label",
			history:         multipleMessages("Cross-Examination"),
			wantInstruction: "Respond to the user’s question or point directly, then pose a relevant question",
			wantPhaseLabel:  "Cross Examination",
		},
		{
			name:            "cross examination with canonical label",
			history:         multipleMessages("Cross Examination"),
			wantInstruction: "Respond to the user’s question or point directly, then pose a relevant question",
			wantPhaseLabel:  "Cross Examination",
		},
		{
			name:            "first rebuttal alias",
			history:         multipleMessages("First Rebuttal"),
			wantInstruction: "Respond to the user’s question or point directly, then pose a relevant question",
			wantPhaseLabel:  "Cross Examination",
		},
		{
			name:            "second rebuttal alias",
			history:         multipleMessages("Second Rebuttal"),
			wantInstruction: "Respond to the user’s question or point directly, then pose a relevant question",
			wantPhaseLabel:  "Cross Examination",
		},
		{
			name:            "closing with plural label",
			history:         multipleMessages("Closing Statements"),
			wantInstruction: "Summarize the key points from the debate, reinforce your stance",
			wantPhaseLabel:  "Closing Statement",
		},
		{
			name:            "closing with singular label",
			history:         multipleMessages("Closing Statement"),
			wantInstruction: "Summarize the key points from the debate, reinforce your stance",
			wantPhaseLabel:  "Closing Statement",
		},
		{
			name:            "case and whitespace variations",
			history:         multipleMessages("  cRoSs- \t Examination  "),
			wantInstruction: "Respond to the user’s question or point directly, then pose a relevant question",
			wantPhaseLabel:  "Cross Examination",
		},
		{
			name:            "unknown phase uses generic instruction",
			history:         multipleMessages("Practice Round"),
			wantInstruction: "This is the Practice Round phase. Respond to the user’s latest point",
			wantPhaseLabel:  "Practice Round",
		},
		{
			name:            "missing phase in later history uses generic instruction",
			history:         multipleMessages(""),
			wantInstruction: "The current debate phase is unspecified.",
			wantPhaseLabel:  "unspecified",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			prompt := constructPrompt(bot, "Should AI governance be used?", test.history, "For", "", 150)
			if !strings.Contains(prompt, test.wantInstruction) {
				t.Fatalf("prompt does not contain expected phase instruction %q", test.wantInstruction)
			}
			if test.wantUserArgument != "" && !strings.Contains(prompt, test.wantUserArgument) {
				t.Fatalf("prompt does not contain the user argument %q", test.wantUserArgument)
			}
			if test.wantPhaseLabel != "" && !strings.Contains(prompt, "in the "+test.wantPhaseLabel+" phase") {
				t.Fatalf("prompt does not label the phase as %q", test.wantPhaseLabel)
			}
		})
	}
}

func TestConstructPromptCrossExaminationTurnInstructions(t *testing.T) {
	bot := GetBotPersonality("Moderate Mike")
	history := []models.Message{
		{Sender: "User", Text: "How would the city fund reliable service?", Phase: "Cross Examination"},
	}

	tests := []struct {
		name                string
		extraContext        string
		wantInstruction     string
		unwantedInstruction string
	}{
		{
			name:                "answer turn responds without asking another question",
			extraContext:        "Answer this question: How would the city fund reliable service?",
			wantInstruction:     "Answer the supplied question directly and do not append another question",
			unwantedInstruction: "then pose a relevant question to advance the debate",
		},
		{
			name:            "question turn advances debate with a question",
			extraContext:    "Ask a clear and concise question challenging your opponent.",
			wantInstruction: "then pose a relevant question to advance the debate",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			prompt := constructPrompt(bot, "Should AI governance be used?", history, "For", test.extraContext, 150)
			if !strings.Contains(prompt, test.wantInstruction) {
				t.Fatalf("prompt does not contain expected instruction %q", test.wantInstruction)
			}
			if !strings.Contains(prompt, "Additional context: "+test.extraContext) {
				t.Fatalf("prompt does not contain the supplied extra context %q", test.extraContext)
			}
			if test.unwantedInstruction != "" && strings.Contains(prompt, test.unwantedInstruction) {
				t.Fatalf("prompt contains unwanted instruction %q", test.unwantedInstruction)
			}
		})
	}
}

func TestConstructPromptDebatePriorityAcrossPersonalitiesAndPhases(t *testing.T) {
	const topic = "Should public transit be free?"

	personalities := []struct {
		name        string
		styleMarker string
	}{
		{name: "Rookie Rick", styleMarker: "Hesitant, earnest"},
		{name: "Casual Casey", styleMarker: "Laid-back, friendly, and carefree"},
		{name: "Yoda", styleMarker: "Wise, cryptic, and serene"},
		{name: "Sassy Sarah", styleMarker: "Witty, confident, and playfully sharp"},
		{name: "Default", styleMarker: "Neutral, clear, and professional"},
	}
	stances := []string{"For", "Against"}
	phases := []struct {
		name            string
		history         []models.Message
		wantInstruction string
		wantUserMessage string
	}{
		{
			name:            "initial opening",
			wantInstruction: "Introduce the topic, clearly state your stance",
		},
		{
			name: "user-first opening",
			history: []models.Message{
				{Sender: "User", Text: "Free public transit can reduce congestion by making shared travel easier to choose.", Phase: "Opening Statements"},
			},
			wantInstruction: "Respond to the user’s opening statement by reinforcing your stance",
			wantUserMessage: "Free public transit can reduce congestion by making shared travel easier to choose.",
		},
		{
			name: "cross examination",
			history: []models.Message{
				{Sender: "User", Text: "How would the city fund reliable service?", Phase: "Cross Examination"},
			},
			wantInstruction: "Respond to the user’s question or point directly, then pose a relevant question",
			wantUserMessage: "How would the city fund reliable service?",
		},
		{
			name: "closing statement",
			history: []models.Message{
				{Sender: "User", Text: "The city should weigh access against the cost of service.", Phase: "Closing Statements"},
			},
			wantInstruction: "Summarize the key points from the debate, reinforce your stance",
			wantUserMessage: "The city should weigh access against the cost of service.",
		},
	}
	requirementFragments := []string{
		"Topic relevance: Address the assigned debate topic directly",
		"Assigned stance: Consistently defend the supplied For/Against stance",
		"Phase compliance: Follow the current phase requirements",
		"Substantive reasoning: Give actual debate arguments",
		"Personality boundary: Personality may affect tone, vocabulary, rhetorical presentation, and brief relevant character references only",
		"No evasion: Do not evade the question",
		"Debate Strategy (follow only when consistent with the mandatory Debate Requirements)",
		"Intellectual Approach (presentation/personality characteristic only)",
		"Moral Alignment (presentation/personality characteristic only)",
		"Philosophical Tenets may provide relevant rhetorical framing, but must not determine or override the assigned For/Against stance",
		"No personality field may change the assigned side, debate topic, current phase, or substantive conclusion.",
		"If the user's argument is relevant, respond with substantive debate reasoning.",
		"If the input is unclear or empty, ask one brief clarification question.",
		"If the input is off-topic, briefly and politely redirect to the assigned debate topic and stance.",
		"Do not use clarification or redirection as an excuse for unrelated persona dialogue.",
	}

	for _, personality := range personalities {
		for _, stance := range stances {
			for _, phase := range phases {
				t.Run(personality.name+"/"+stance+"/"+phase.name, func(t *testing.T) {
					prompt := constructPrompt(GetBotPersonality(personality.name), topic, phase.history, stance, "", 150)

					for _, fragment := range requirementFragments {
						if !strings.Contains(prompt, fragment) {
							t.Errorf("prompt is missing required instruction %q", fragment)
						}
					}
					if !strings.Contains(prompt, personality.styleMarker) {
						t.Errorf("prompt does not retain %s style marker %q", personality.name, personality.styleMarker)
					}
					if !strings.Contains(prompt, topic) {
						t.Errorf("prompt does not contain topic %q", topic)
					}
					if !strings.Contains(prompt, "Your stance is: "+stance+".") {
						t.Errorf("prompt does not contain assigned stance %q", stance)
					}
					if !strings.Contains(prompt, phase.wantInstruction) {
						t.Errorf("prompt does not contain phase instruction %q", phase.wantInstruction)
					}
					if phase.wantUserMessage != "" && !strings.Contains(prompt, phase.wantUserMessage) {
						t.Errorf("prompt does not contain the user's message %q", phase.wantUserMessage)
					}

					requirementsIndex := strings.Index(prompt, "Debate Requirements (highest priority):")
					personalityIndex := strings.Index(prompt, "- Personality Instructions:")
					if requirementsIndex < 0 || personalityIndex < 0 || requirementsIndex >= personalityIndex {
						t.Error("debate requirements must precede personality instructions")
					}
				})
			}
		}
	}
}
