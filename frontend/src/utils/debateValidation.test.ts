import { describe, expect, it } from "vitest";
import { isDebateJudgment } from "./debateValidation";

const judgment = {
  opening_statement: {
    for: { score: 8, reason: "Clear opening." },
    against: { score: 7, reason: "Relevant response." },
  },
  cross_examination_questions: {
    for: { score: 8, reason: "Focused question." },
    against: { score: 7, reason: "Useful question." },
  },
  cross_examination_answers: {
    for: { score: 8, reason: "Direct answer." },
    against: { score: 7, reason: "Adequate answer." },
  },
  closing: {
    for: { score: 8, reason: "Strong closing." },
    against: { score: 7, reason: "Good summary." },
  },
  total: { for: 32, against: 28 },
  verdict: {
    winner: "for",
    reason: "More persuasive.",
    congratulations: "Well done.",
    opponent_analysis: "Consider stronger evidence.",
  },
};

describe("isDebateJudgment", () => {
  it("accepts a complete judgment", () => {
    expect(isDebateJudgment(judgment)).toBe(true);
  });

  it.each([null, [], "invalid", { ...judgment, total: null }])(
    "rejects malformed judgment data",
    (value) => {
      expect(isDebateJudgment(value)).toBe(false);
    }
  );
});
