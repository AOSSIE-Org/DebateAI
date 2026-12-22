import config from "../config/config";
import { safeJsonObject } from "../utils/safeJson";
interface ApiError {
  error?: string;
  message?: string;
}
const baseURL = config.baseUrl || "http://localhost:1313";

export interface GamificationEvent {
  type: "badge_awarded" | "score_updated" | "connected";
  userId: string;
  badgeName?: string;
  points?: number;
  newScore?: number;
  action?: string;
  timestamp: string;
  message?: string;
}

export interface AwardBadgeRequest {
  badgeName: string;
  userId?: string;
  metadata?: Record<string, unknown>;
}

export interface UpdateScoreRequest {
  points: number;
  action: string;
  metadata?: Record<string, unknown>;
}

export interface LeaderboardEntry {
  id: string;
  rank: number;
  name: string;
  score: number;
  rating: number;
  avatarUrl: string;
  currentUser: boolean;
}

export interface LeaderboardResponse {
  debaters: LeaderboardEntry[];
  total: number;
}

export const fetchGamificationLeaderboard = async (
  token: string
): Promise<LeaderboardResponse> => {
  const response = await fetch(`${baseURL}/api/leaderboard`, {
    method: "GET",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error(`Failed to fetch leaderboard: ${response.status}`);
  }

  const data = await safeJsonObject<LeaderboardResponse>(response, {
    debaters: [],
    total: 0,
  });

  if (!Array.isArray(data.debaters)) {
    throw new Error("Invalid gamification leaderboard response");
  }

  return data;
};

export const awardBadge = async (
  token: string,
  request: AwardBadgeRequest
) => {
  const response = await fetch(`${baseURL}/api/award-badge`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify(request),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || `Failed to award badge: ${response.status}`
    );
  }

  return safeJsonObject<Record<string, unknown>>(response, {});
};

export const updateScore = async (
  token: string,
  request: UpdateScoreRequest
) => {
  const response = await fetch(`${baseURL}/api/update-score`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify(request),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error ||
        error.message ||
        `Failed to update score: ${response.status}`
    );
  }

  return safeJsonObject<Record<string, unknown>>(response, {});
};

export const createGamificationWebSocket = (
  token: string,
  onMessage: (event: GamificationEvent) => void,
  onError?: (error: Event) => void,
  onClose?: () => void
): WebSocket => {
  const target = new URL("/ws/gamification", baseURL);
  target.protocol = target.protocol === "https:" ? "wss:" : "ws:";
  target.searchParams.set("token", token);
  const wsURL = target.toString();
  const ws = new WebSocket(wsURL);

  ws.onopen = () => {
    console.log("Connected to gamification WebSocket");
  };

  ws.onmessage = (event) => {
    try {
      const data: GamificationEvent = JSON.parse(event.data);
      onMessage(data);
    } catch (error) {
      console.error("Error parsing gamification event:", error);
    }
  };

  ws.onerror = (error) => {
    console.error("Gamification WebSocket error:", error);
    if (onError) onError(error);
  };

  ws.onclose = () => {
    console.log("Gamification WebSocket closed");
    if (onClose) onClose();
  };

  return ws;
};

