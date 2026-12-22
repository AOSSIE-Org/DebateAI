export interface DebateJudgment {
  opening_statement: {
    for: { score: number; reason: string };
    against: { score: number; reason: string };
  };
  cross_examination_questions: {
    for: { score: number; reason: string };
    against: { score: number; reason: string };
  };
  cross_examination_answers: {
    for: { score: number; reason: string };
    against: { score: number; reason: string };
  };
  closing: {
    for: { score: number; reason: string };
    against: { score: number; reason: string };
  };
  total: { for: number; against: number };
  verdict: {
    winner: string;
    reason: string;
    congratulations: string;
    opponent_analysis: string;
  };
}

export function isDebateJudgment(value: unknown): value is DebateJudgment {
  if (
    typeof value !== "object" ||
    value === null ||
    Array.isArray(value)
  ) {
    return false;
  }
  const judgment = value as Record<string, unknown>;
  const isSideScore = (entry: unknown): boolean =>
    typeof entry === "object" &&
    entry !== null &&
    !Array.isArray(entry) &&
    typeof (entry as Record<string, unknown>).score === "number" &&
    Number.isFinite((entry as Record<string, unknown>).score) &&
    typeof (entry as Record<string, unknown>).reason === "string";
  const hasBothSides = (entry: unknown): boolean => {
    if (
      typeof entry !== "object" ||
      entry === null ||
      Array.isArray(entry)
    ) {
      return false;
    }
    const sides = entry as Record<string, unknown>;
    return isSideScore(sides.for) && isSideScore(sides.against);
  };
  const total = judgment.total;
  const verdict = judgment.verdict;
  return (
    hasBothSides(judgment.opening_statement) &&
    hasBothSides(judgment.cross_examination_questions) &&
    hasBothSides(judgment.cross_examination_answers) &&
    hasBothSides(judgment.closing) &&
    typeof total === "object" &&
    total !== null &&
    !Array.isArray(total) &&
    typeof (total as Record<string, unknown>).for === "number" &&
    Number.isFinite((total as Record<string, unknown>).for) &&
    typeof (total as Record<string, unknown>).against === "number" &&
    Number.isFinite((total as Record<string, unknown>).against) &&
    typeof verdict === "object" &&
    verdict !== null &&
    !Array.isArray(verdict) &&
    typeof (verdict as Record<string, unknown>).winner === "string" &&
    typeof (verdict as Record<string, unknown>).reason === "string" &&
    typeof (verdict as Record<string, unknown>).congratulations === "string" &&
    typeof (verdict as Record<string, unknown>).opponent_analysis === "string"
  );
}
