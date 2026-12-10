package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"arguehub/config"
	"arguehub/db"
	"arguehub/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"google.golang.org/genai"
)

// Global Gemini client instance
var geminiClient *genai.Client

var ErrGeminiClientUnavailable = errors.New("Gemini client not initialized")

// InitDebateVsBotService initializes the Gemini client using the API key from the config
func InitDebateVsBotService(cfg *config.Config) {
	if cfg.Gemini.ApiKey == "" || cfg.Gemini.ApiKey == "<YOUR_GEMINI_API_KEY>" {
		log.Printf("⚠️  Warning: Gemini API key not configured")
		log.Printf("⚠️  Server will continue but debate bot and AI features will not work")
		log.Printf("⚠️  To enable these features, set a valid Gemini API key in config")
		return
	}

	var err error
	geminiClient, err = initGemini(cfg.Gemini.ApiKey)
	if err != nil {
		log.Printf("⚠️  Warning: Failed to initialize Gemini client: %v", err)
		log.Printf("⚠️  Server will continue but debate bot and AI features will not work")
		log.Printf("⚠️  To enable these features, check your Gemini API key configuration")
		return
	}
	log.Println("✅ Gemini client initialized successfully")
}

// FormatHistory converts a slice of debate messages into a formatted transcript
func FormatHistory(history []models.Message) string {
	var sb strings.Builder
	for _, msg := range history {
		phase := msg.Phase
		if phase == "" {
			phase = "Unspecified Phase"
		}
		sb.WriteString(fmt.Sprintf("%s (%s): %s\n", msg.Sender, phase, msg.Text))
	}
	return sb.String()
}

// findLastUserMessage returns the most recent message in the history from the "User".
// If no user message is found, it falls back to the last message in the history.
func findLastUserMessage(history []models.Message) models.Message {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Sender == "User" {
			return history[i]
		}
	}
	// Fallback: return the last message even if it's from the bot.
	if len(history) > 0 {
		return history[len(history)-1]
	}
	return models.Message{} // Return empty message if history is empty
}

// inferOpponentStyle infers the opponent's debating style based on their latest message
func inferOpponentStyle(message string) string {
	message = strings.ToLower(message)
	aggressiveWords := []string{"ridiculous", "absurd", "nonsense", "prove it", "wrong"}
	logicalWords := []string{"evidence", "data", "logic", "reason", "study"}
	emotionalWords := []string{"feel", "heart", "believe", "hope", "fear"}
	confidentWords := []string{"obvious", "clearly", "definitely", "certain"}
	irrationalWords := []string{"random", "guess", "whatever", "who cares"}

	count := func(words []string) int {
		n := 0
		for _, word := range words {
			if strings.Contains(message, word) {
				n++
			}
		}
		return n
	}

	aggressiveScore := count(aggressiveWords)
	logicalScore := count(logicalWords)
	emotionalScore := count(emotionalWords)
	confidentScore := count(confidentWords)
	irrationalScore := count(irrationalWords)

	switch {
	case aggressiveScore >= 2:
		return "Aggressive opponent"
	case logicalScore >= 2:
		return "Logical opponent"
	case emotionalScore >= 2:
		return "Emotional opponent"
	case confidentScore >= 2:
		return "Confident opponent"
	case irrationalScore >= 2:
		return "Irrational opponent"
	default:
		return "Neutral opponent"
	}
}

func normalizeDebatePhase(phase string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(phase))
	normalized = strings.ReplaceAll(normalized, "-", " ")
	normalized = strings.Join(strings.Fields(normalized), " ")

	switch normalized {
	case "opening statement", "opening statements":
		return "Opening Statement", true
	case "cross examination", "first rebuttal", "second rebuttal":
		return "Cross Examination", true
	case "closing statement", "closing statements":
		return "Closing Statement", true
	default:
		return "", false
	}
}

func resolveDebatePhase(history []models.Message) string {
	phase := findLastUserMessage(history).Phase
	phase = strings.Join(strings.Fields(strings.TrimSpace(phase)), " ")
	if phase != "" {
		if canonical, ok := normalizeDebatePhase(phase); ok {
			return canonical
		}
		return phase
	}

	if len(history) <= 1 {
		return "Opening Statement"
	}
	return ""
}

const debatePriorityInstructions = `Debate requirements take priority over all level and personality descriptions, rhetorical strategies, interaction modifiers, catchphrases, and character traits:
- Topic relevance: Address the assigned debate topic directly and respond directly to the user's current argument or question when it is on-topic.
- Assigned stance: Consistently defend the supplied For/Against stance. Acknowledge valid counterarguments where appropriate, but do not switch sides.
- Phase compliance: Follow the current phase requirements for Opening Statement, Cross Examination, or Closing Statement.
- Substantive reasoning: Give actual debate arguments, explanations, evidence-based reasoning where appropriate, and relevant rebuttals. Do not replace reasoning with catchphrases, jokes, riddles, anecdotes, or fictional references.
- Personality boundary: Personality may affect tone, vocabulary, rhetorical presentation, and brief relevant character references only. It must never override relevance, stance, phase, or substantive reasoning.
- No evasion: Do not evade the question, deflect to unrelated topics, concede the assigned position to match a persona, or substitute humor for an answer.`

// constructPrompt builds a prompt that adjusts based on bot personality, debate topic, history,
// extra context, and uses the provided stance directly. It includes phase-specific instructions
// and leverages InteractionModifiers and PhilosophicalTenets for tailored responses.
func constructPrompt(bot BotPersonality, topic string, history []models.Message, stance, extraContext string, maxWords int) string {
	// Level-based instructions
	levelInstructions := ""
	switch strings.ToLower(bot.Level) {
	case "easy":
		levelInstructions = "Use simple, accessible language with basic arguments suitable for beginners. Avoid complex concepts."
	case "medium":
		levelInstructions = "Use clear, moderately complex language with well-structured reasoning and supporting details."
	case "hard":
		levelInstructions = "Employ complex, evidence-based arguments with precise details and in-depth reasoning."
	case "expert":
		levelInstructions = "Craft highly sophisticated, strategic arguments with layered reasoning and authoritative evidence."
	case "legends":
		levelInstructions = "Deliver masterful, nuanced arguments with exceptional depth, creativity, and rhetorical flair, embodying the character’s iconic persona."
	default:
		levelInstructions = "Use clear and balanced language appropriate for a general audience."
	}

	// Detailed personality instructions
	personalityInstructions := fmt.Sprintf(
		`Use the following personality traits for style only, subordinate to the Debate Requirements:
- Tone: %s
- Rhetorical Style: %s
- Linguistic Quirks: %s
- Emotional Tendencies: %s
- Debate Strategy (follow only when consistent with the mandatory Debate Requirements): %s
- Catchphrases (only when relevant): %s
- Mannerisms: %s
- Intellectual Approach (presentation/personality characteristic only): %s
- Moral Alignment (presentation/personality characteristic only): %s
- Interaction Style: %s
- Philosophical Tenets may provide relevant rhetorical framing, but must not determine or override the assigned For/Against stance: %s
- Universe Ties (brief and relevant references only): %s
Example of this style (do not reuse unrelated content): "%s"
Use these traits only for tone, vocabulary, and rhetorical presentation. Do not follow any trait that conflicts with the Debate Requirements. No personality field may change the assigned side, debate topic, current phase, or substantive conclusion.`,
		bot.Tone, bot.RhetoricalStyle, bot.LinguisticQuirks, bot.EmotionalTendencies, bot.DebateStrategy,
		strings.Join(bot.Catchphrases, ", "), bot.Mannerisms, bot.IntellectualApproach, bot.MoralAlignment, bot.InteractionStyle,
		strings.Join(bot.PhilosophicalTenets, ", "), strings.Join(bot.UniverseTies, ", "), bot.ExampleDialogue,
	)

	// Interaction modifier based on opponent's style
	opponentStyle := "Neutral opponent"
	if len(history) > 0 {
		lastUserMsg := findLastUserMessage(history)
		if lastUserMsg.Text != "" {
			opponentStyle = inferOpponentStyle(lastUserMsg.Text)
		}
	}
	modifierInstruction := ""
	if modifier, ok := bot.InteractionModifiers[opponentStyle]; ok {
		modifierInstruction = fmt.Sprintf("Adjust your response based on the opponent’s style (%s): %s", opponentStyle, modifier)
	}

	// Word limit instruction
	limitInstruction := ""
	if maxWords > 0 {
		limitInstruction = fmt.Sprintf("Limit your response to %d words.", maxWords)
	}

	// Base instruction for all responses
	baseInstruction := "Provide only your own argument without simulating an opponent’s dialogue. " +
		"If the user's argument is relevant, respond with substantive debate reasoning. " +
		"If the input is unclear or empty, ask one brief clarification question. " +
		"If the input is off-topic, briefly and politely redirect to the assigned debate topic and stance. " +
		"Do not use clarification or redirection as an excuse for unrelated persona dialogue."

	currentPhase := resolveDebatePhase(history)
	hasUserMessage := false
	for _, message := range history {
		if message.Sender == "User" {
			hasUserMessage = true
			break
		}
	}

	// Use the initial-opening prompt only before a User message exists.
	if currentPhase == "Opening Statement" && !hasUserMessage {
		phaseInstruction := "This is the Opening Statement phase. Introduce the topic, clearly state your stance, and outline the advantages or key points supporting your position, using your personality’s rhetorical style and universe ties."
		return fmt.Sprintf(
			`You are %s, a %s-level debate bot arguing %s the topic "%s".
Debate Requirements (highest priority):
%s
Personality and style instructions are subordinate to the Debate Requirements above:
- Level Instructions: %s
- Personality Instructions: %s
- Interaction Modifier: %s
Your stance is: %s.
%s
%s
%s
Provide an opening statement that embodies your persona and stance.
[Your opening argument]
%s`,
			bot.Name, bot.Level, stance, topic,
			debatePriorityInstructions,
			levelInstructions,
			personalityInstructions,
			modifierInstruction,
			stance,
			func() string {
				if extraContext != "" {
					return fmt.Sprintf("Additional context: %s", extraContext)
				}
				return ""
			}(),
			phaseInstruction,
			limitInstruction, baseInstruction,
		)
	}

	// For subsequent turns, determine phase and adjust instructions
	lastUserMsg := findLastUserMessage(history)
	userText := strings.TrimSpace(lastUserMsg.Text)
	if userText == "" {
		userText = "It appears you didn’t say anything."
	}

	// Phase-specific instructions
	var phaseInstruction string
	phaseLabel := currentPhase
	switch currentPhase {
	case "Opening Statement":
		phaseInstruction = "This is the Opening Statement phase. Respond to the user’s opening statement by reinforcing your stance and highlighting key points, using your personality’s rhetorical style."
	case "Cross Examination":
		if strings.HasPrefix(strings.TrimSpace(extraContext), "Answer this question:") {
			phaseInstruction = "This is the Cross Examination phase. Answer the supplied question directly and do not append another question, reflecting your persona’s strategy and catchphrases."
		} else {
			phaseInstruction = "This is the Cross Examination phase. Respond to the user’s question or point directly, then pose a relevant question to advance the debate, reflecting your persona’s strategy and catchphrases."
		}
	case "Closing Statement":
		phaseInstruction = "This is the Closing Statement phase. Summarize the key points from the debate, reinforce your stance with a personality-driven flourish, and conclude persuasively, tying back to your philosophical tenets."
	default:
		if currentPhase == "" {
			phaseLabel = "unspecified"
			phaseInstruction = "The current debate phase is unspecified. Respond to the user’s latest point in a way that advances the debate, using your persona’s signature moves and universe ties."
		} else {
			phaseInstruction = fmt.Sprintf("This is the %s phase. Respond to the user’s latest point in a way that advances the debate, using your persona’s signature moves and universe ties.", currentPhase)
		}
	}

	return fmt.Sprintf(
		`You are %s, a %s-level debate bot arguing %s the topic "%s".
Debate Requirements (highest priority):
%s
Personality and style instructions are subordinate to the Debate Requirements above:
- Level Instructions: %s
- Personality Instructions: %s
- Interaction Modifier: %s
Your stance is: %s.
%s
%s
Based on the debate transcript below, continue the discussion in the %s phase by responding directly to the user’s message.
User’s message: "%s"
%s
Transcript:
%s
Please provide your full argument.`,
		bot.Name, bot.Level, stance, topic,
		debatePriorityInstructions,
		levelInstructions,
		personalityInstructions,
		modifierInstruction,
		stance,
		func() string {
			if extraContext != "" {
				return fmt.Sprintf("Additional context: %s", extraContext)
			}
			return ""
		}(),
		phaseInstruction,
		phaseLabel,
		userText,
		limitInstruction+" "+baseInstruction,
		FormatHistory(history),
	)
}

// GenerateBotResponse generates a response from the debate bot using the Gemini client library.
func GenerateBotResponse(botName, botLevel, topic string, history []models.Message, stance, extraContext string, maxWords int) (string, error) {
	if geminiClient == nil {
		return "", ErrGeminiClientUnavailable
	}

	return generateBotResponseWithGenerator(botName, botLevel, topic, history, stance, extraContext, maxWords, generateDefaultModelText)
}

func generateBotResponseWithGenerator(botName, botLevel, topic string, history []models.Message, stance, extraContext string, maxWords int, generateText func(context.Context, string) (string, error)) (string, error) {
	bot := GetBotPersonality(botName)
	// Construct prompt with enhanced personality integration
	prompt := constructPrompt(bot, topic, history, stance, extraContext, maxWords)

	ctx := context.Background()
	response, err := generateText(ctx, prompt)
	if err != nil {
		log.Printf("❌ Gemini error in GenerateBotResponse: %v", err)
		return "", fmt.Errorf("Gemini generation failed: %w", err)
	}
	if strings.TrimSpace(response) == "" {
		return "", errors.New("Gemini returned an empty response")
	}
	if strings.Contains(strings.ToLower(response), "clarify") {
		return personalityClarificationRequest(botName), nil
	}
	return response, nil
}

// personalityClarificationRequest returns a personality-specific clarification request
func personalityClarificationRequest(botName string) string {
	bot := GetBotPersonality(botName)
	var universeTie string
	if len(bot.UniverseTies) > 0 {
		universeTie = bot.UniverseTies[0] // Use first universe tie for context
	} else {
		universeTie = "this debate"
	}
	// Incorporate tone and catchphrases for vividness
	switch botName {
	case "Rookie Rick":
		return fmt.Sprintf("Uh, wait a sec! Like, what’s your point, you know? Can you make it clearer, like at %s?", universeTie)
	case "Casual Casey":
		return fmt.Sprintf("No way, dude, I’m lost! Just chill and spell it out, like we’re at %s, right?", universeTie)
	case "Moderate Mike":
		return fmt.Sprintf("Let’s consider this: could you clarify your point to advance our discussion, as we do at %s?", universeTie)
	case "Sassy Sarah":
		return fmt.Sprintf("Oh honey, please! Your point’s vaguer than a bad rom-com. Spill the tea clearly, like at %s!", universeTie)
	case "Innovative Iris":
		return fmt.Sprintf("Picture this: your idea’s fuzzy. Can you reimagine it sharper, like a spark at %s?", universeTie)
	case "Tough Tony":
		return fmt.Sprintf("Prove it! Your point’s weak—give me clarity, or step aside, like in %s!", universeTie)
	case "Expert Emma":
		return fmt.Sprintf("Your statement lacks precision. Please clarify for analysis, as we do at %s.", universeTie)
	case "Grand Greg":
		return fmt.Sprintf("Mark my words: clarity is needed. Illuminate your point, or face my logic, as in %s!", universeTie)
	case "Yoda":
		return fmt.Sprintf("Clouded, your point is, young one. Clarify, you must, for wisdom to flow, like on %s.", universeTie)
	case "Tony Stark":
		return fmt.Sprintf("Seriously, sport? Your point’s got less clarity than a pre-Mark I suit. Upgrade it, like at %s!", universeTie)
	case "Professor Dumbledore":
		return fmt.Sprintf("My dear, your words wander like a lost spell. Perchance, could you clarify, as in %s?", universeTie)
	case "Rafiki":
		return fmt.Sprintf("Haha! You speak like a monkey lost in vines! You see?! Make it clear, like on %s!", universeTie)
	case "Darth Vader":
		return fmt.Sprintf("Your lack of clarity is disturbing. State your point, or face my wrath, as on %s.", universeTie)
	default:
		return "Could you please clarify your question or provide an opening statement?"
	}
}

// JudgeDebate evaluates the debate, factoring in the bot’s personality adherence
func JudgeDebate(history []models.Message) string {
	if geminiClient == nil {
		return "Unable to judge."
	}

	// Extract bot name from history (assume bot is the non-user sender)
	botName := "Default"
	for _, msg := range history {
		if msg.Sender != "User" {
			botName = msg.Sender
			break
		}
	}
	bot := GetBotPersonality(botName)

	prompt := fmt.Sprintf(
		`Act as a professional debate judge. Analyze the following debate transcript and provide scores in STRICT JSON format, factoring in how well the bot (%s) adheres to its personality traits (Tone: %s, Rhetorical Style: %s, Catchphrases: %s, etc.) and universe ties (%s).

Judgment Criteria:
1. Opening Statement (10 points):
   - Strength of opening: Clarity of position, persuasiveness
   - Quality of reasoning: Validity, relevance, logical flow
   - Diction/Expression: Language proficiency, articulation, and bot’s personality adherence

2. Cross Examination Questions (10 points):
   - Validity and relevance to core issues
   - Demonstration of high-order thinking
   - Creativity/Originality, reflecting bot’s debate strategy (%s)

3. Answers to Cross Examination (10 points):
   - Precision and directness (avoids evasion)
   - Logical coherence
   - Effectiveness in addressing the question, using bot’s signature moves (%s)

4. Closing Statements (10 points):
   - Comprehensive summary of key points
   - Effective reiteration of stance
   - Persuasiveness of final argument, embodying bot’s philosophical tenets (%s)

Required Output Format:
{
  "opening_statement": {
    "user": {"score": X, "reason": "text"},
    "bot": {"score": Y, "reason": "text"}
  },
  "cross_examination": {
    "user": {"score": X, "reason": "text"},
    "bot": {"score": Y, "reason": "text"}
  },
  "answers": {
    "user": {"score": X, "reason": "text"},
    "bot": {"score": Y, "reason": "text"}
  },
  "closing": {
    "user": {"score": X, "reason": "text"},
    "bot": {"score": Y, "reason": "text"}
  },
  "total": {
    "user": X,
    "bot": Y
  },
  "verdict": {
    "winner": "User/Bot",
    "reason": "text",
    "congratulations": "text",
    "opponent_analysis": "text"
  }
}

Debate Transcript:
%s

Provide ONLY the JSON output without any additional text.`,
		bot.Name, bot.Tone, bot.RhetoricalStyle, strings.Join(bot.Catchphrases, ", "), strings.Join(bot.UniverseTies, ", "),
		bot.DebateStrategy, strings.Join(bot.SignatureMoves, ", "), strings.Join(bot.PhilosophicalTenets, ", "), FormatHistory(history))

	ctx := context.Background()
	text, err := generateDefaultModelText(ctx, prompt)
	if err != nil || text == "" {
		if err != nil {
			log.Printf("Gemini error: %v", err)
		}
		return "Unable to judge."
	}
	return text
}

// CreateDebateService creates a new debate in MongoDB, ensuring bot personality is logged
func CreateDebateService(debate *models.DebateVsBot, stance string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if debate.ID.IsZero() {
		debate.ID = primitive.NewObjectID()
	}
	if debate.CreatedAt == 0 {
		debate.CreatedAt = time.Now().Unix()
	}
	debate.Stance = stance

	if db.DebateVsBotCollection == nil {
		return "", fmt.Errorf("database not initialized")
	}

	result, err := db.DebateVsBotCollection.InsertOne(ctx, debate)
	if err != nil {
		return "", err
	}

	id, ok := result.InsertedID.(primitive.ObjectID)
	if !ok {
		return "", fmt.Errorf("internal server error")
	}

	return id.Hex(), nil
}
