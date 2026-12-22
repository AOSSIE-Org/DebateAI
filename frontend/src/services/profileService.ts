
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

interface ProfileData {
  profile: {
    displayName: string;
    email: string;
    bio: string;
    rating: number;
    score?: number;
    badges?: string[];
    currentStreak?: number;
    twitter?: string;
    instagram?: string;
    linkedin?: string;
    avatarUrl?: string;
  };
  leaderboard: Array<{
    rank: number;
    name: string;
    score: number;
    avatarUrl: string;
    currentUser?: boolean;
  }>;
  stats: {
    wins: number;
    losses: number;
    draws: number;
    winRate?: number;
    totalDebates?: number;
    eloHistory: Array<{ elo: number; date: string }>;
    debateHistory: Array<{
      topic: string;
      result: "win" | "loss" | "draw";
      eloChange: number;
    }> | null;
    recentDebates?: Array<{
      id: string;
      topic: string;
      result: "win" | "loss" | "draw" | "pending";
      opponent: string;
      debateType: "user_vs_bot" | "user_vs_user";
      date: string;
      eloChange?: number;
    }>;
  };
}

interface ApiError {
  error?: string;
  message?: string;
}

export const getProfile = async (token: string) => {
  const response = await fetch(`${baseURL}/user/fetchprofile`, {
    method: "GET",
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(error.error || error.message || "Failed to fetch profile");
  }

  const data = await safeJsonObject<ProfileData>(response, {
    profile: {} as ProfileData["profile"],
    leaderboard: [],
    stats: {} as ProfileData["stats"],
  });

  if (
    !data.profile ||
    typeof data.profile !== "object" ||
    Array.isArray(data.profile) ||
    typeof data.profile.displayName !== "string" ||
    typeof data.profile.email !== "string" ||
    typeof data.profile.bio !== "string" ||
    typeof data.profile.rating !== "number" ||
    !Array.isArray(data.leaderboard) ||
    !data.leaderboard.every(
      (entry) =>
        typeof entry === "object" &&
        entry !== null &&
        !Array.isArray(entry) &&
        typeof entry.rank === "number" &&
        typeof entry.name === "string" &&
        typeof entry.score === "number" &&
        typeof entry.avatarUrl === "string"
    ) ||
    !data.stats ||
    typeof data.stats !== "object" ||
    Array.isArray(data.stats) ||
    typeof data.stats.wins !== "number" ||
    typeof data.stats.losses !== "number" ||
    typeof data.stats.draws !== "number" ||
    !Array.isArray(data.stats.eloHistory) ||
    !(data.stats.debateHistory === null ||
      Array.isArray(data.stats.debateHistory)) ||
    (data.stats.recentDebates !== undefined &&
      !Array.isArray(data.stats.recentDebates))
  ) {
    throw new Error("Invalid profile response from server");
  }

  return data;
};

export const updateProfile = async (
  token: string,
  displayName: string,
  bio: string,
  twitter?: string,
  instagram?: string,
  linkedin?: string,
  avatarUrl?: string
) => {
  const response = await fetch(`${baseURL}/user/updateprofile`, {
    method: "PUT",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({
      displayName,
      bio,
      twitter,
      instagram,
      linkedin,
      avatarUrl,
    }),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message || "Failed to update profile"
    );
  }

  return safeJsonObject<Record<string, unknown>>(response, {});
};

export const checkDisplayNameAvailability = async (
  token: string,
  displayName: string
): Promise<{ available: boolean }> => {
  const response = await fetch(
    `${baseURL}/user/check-displayname?displayName=${encodeURIComponent(displayName)}`,
    {
      method: "GET",
      headers: { Authorization: `Bearer ${token}` },
    }
  );

  if (!response.ok) {
    throw new Error("Failed to check display name");
  }

  const data = await safeJsonObject<{ available?: unknown }>(response, {});

  if (typeof data.available !== "boolean") {
    throw new Error("Invalid display name availability response");
  }

  return { available: data.available };
};

export const getLeaderboard = async () => {
  const response = await fetch(`${baseURL}/leaderboard`, {
    method: "GET",
  });

  if (!response.ok) {
    throw new Error("Failed to fetch leaderboard");
  }

  return safeJsonObject<Record<string, unknown>>(response, {});
};
