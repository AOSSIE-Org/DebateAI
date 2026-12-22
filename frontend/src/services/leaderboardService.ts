
import config from "../config/config";
import { safeJsonObject } from "../utils/safeJson";

const baseURL =
  config.baseUrl ??
  (import.meta.env.DEV ? "http://localhost:1313" : undefined);

if (!baseURL) {
  throw new Error(
    "VITE_BASE_URL is not set. Define it in your frontend .env file."
  );
}

interface Debater {
  id: string;
  currentUser: boolean;
  rank: number;
  avatarUrl: string;
  name: string;
  score: number;
  rating: number;
}

interface Stat {
  icon: string;
  value: number | string;
  label: string;
}

interface LeaderboardData {
  debaters: Debater[];
  stats: Stat[];
}

interface ApiError {
  error?: string;
  message?: string;
}

const isDebater = (value: unknown): value is Debater => {
  if (
    typeof value !== "object" ||
    value === null ||
    Array.isArray(value)
  ) {
    return false;
  }
  const entry = value as Record<string, unknown>;
  return (
    typeof entry.id === "string" &&
    typeof entry.currentUser === "boolean" &&
    typeof entry.rank === "number" &&
    typeof entry.avatarUrl === "string" &&
    typeof entry.name === "string" &&
    typeof entry.score === "number" &&
    typeof entry.rating === "number"
  );
};

const isStat = (value: unknown): value is Stat => {
  if (
    typeof value !== "object" ||
    value === null ||
    Array.isArray(value)
  ) {
    return false;
  }
  const entry = value as Record<string, unknown>;
  return (
    typeof entry.icon === "string" &&
    (typeof entry.value === "number" || typeof entry.value === "string") &&
    typeof entry.label === "string"
  );
};

export const fetchLeaderboardData = async (
  token: string
): Promise<LeaderboardData> => {
  const response = await fetch(`${baseURL}/leaderboard`, {
    method: "GET",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message ||
      `Failed to fetch leaderboard: ${response.status}`
    );
  }

  const data = await safeJsonObject<{
    debaters?: unknown;
    stats?: unknown;
  }>(response, {});

  if (
    !Array.isArray(data.debaters) ||
    !data.debaters.every(isDebater) ||
    !Array.isArray(data.stats) ||
    !data.stats.every(isStat)
  ) {
    throw new Error("Invalid leaderboard response from server");
  }

  return {
    debaters: data.debaters,
    stats: data.stats,
  };
};
