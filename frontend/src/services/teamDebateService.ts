import config from "../config/config";
import { Team } from "./teamService";
import { safeJsonObject } from "../utils/safeJson";

interface ApiError {
  error?: string;
  message?: string;
}
// Team debate service for API calls
const API_BASE_URL =
  (config.baseUrl as string | undefined)?.replace(/\/$/, "") ??
  window.location.origin;

function getAuthToken(): string {
  return localStorage.getItem("token") || "";
}

export interface TeamDebateMember {
  userId: string;
  email: string;
  displayName: string;
  avatarUrl?: string;
  elo: number;
  joinedAt: string;
}

export interface TeamDebate {
  id: string;
  team1Id: string;
  team2Id: string;
  team1Name: string;
  team2Name: string;
  team1Members: TeamDebateMember[];
  team2Members: TeamDebateMember[];
  topic: string;
  team1Stance: string;
  team2Stance: string;
  status: string;
  currentTurn: string;
  currentUserId?: string;
  turnCount: number;
  maxTurns: number;
  team1Elo: number;
  team2Elo: number;
  createdAt: string;
  updatedAt: string;
}

export interface ActiveDebateSummary {
  hasActiveDebate: boolean;
  debateId?: string;
  topic?: string;
  status?: string;
}

export interface TeamMatchmakingPoolEntry {
  teamId: string;
  teamName: string;
  captainId: string;
  maxSize: number;
  averageElo: number;
  membersCount: number;
  timestamp: string;
}

export interface TeamMatchmakingPoolResponse {
  poolSize: number;
  teams: TeamMatchmakingPoolEntry[];
}

export interface MatchmakingStatusResponse {
  matched: boolean;
  team?: Team;
  matchId?: string;
}

const isTeamShape = (value: unknown): value is Team => {
  if (
    typeof value !== "object" ||
    value === null ||
    Array.isArray(value)
  ) {
    return false;
  }
  const team = value as Record<string, unknown>;
  return (
    typeof team.id === "string" &&
    typeof team.name === "string" &&
    typeof team.code === "string" &&
    typeof team.captainId === "string" &&
    typeof team.captainEmail === "string" &&
    Array.isArray(team.members) &&
    typeof team.maxSize === "number" &&
    typeof team.averageElo === "number" &&
    typeof team.createdAt === "string" &&
    typeof team.updatedAt === "string"
  );
};

// Create a team debate
export const createTeamDebate = async (
  team1Id: string,
  team2Id: string,
  topic: string
): Promise<TeamDebate> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/team-debates/`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ team1Id, team2Id, topic }),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message || "Failed to create debate"
    );
  }

  const data = await safeJsonObject<TeamDebate>(response, {} as TeamDebate);

  if (!data.id || !data.topic || !Array.isArray(data.team1Members) ||
      !Array.isArray(data.team2Members)) {
    throw new Error("Invalid team debate response");
  }

  return data;
};

// Get a team debate by ID
export const getTeamDebate = async (debateId: string): Promise<TeamDebate> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/team-debates/${debateId}`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get debate");
  }
  const data = await safeJsonObject<TeamDebate>(
  response,
  {} as TeamDebate
);

if (!data.id || !data.topic || !Array.isArray(data.team1Members) ||
    !Array.isArray(data.team2Members)) {
  throw new Error("Invalid team debate response");
}

return data;
};

// Get active debate for a team
export const getActiveTeamDebate = async (
  teamId: string
): Promise<ActiveDebateSummary> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/team-debates/team/${teamId}/active`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get active debate");
  }

  const data = await safeJsonObject<{
    hasActiveDebate?: unknown;
    debateId?: unknown;
    topic?: unknown;
    status?: unknown;
  }>(response, {});
  if (typeof data.hasActiveDebate !== "boolean") {
    throw new Error("Invalid active debate response");
  }
  if (
    (data.debateId !== undefined && typeof data.debateId !== "string") ||
    (data.topic !== undefined && typeof data.topic !== "string") ||
    (data.status !== undefined && typeof data.status !== "string")
  ) {
    throw new Error("Invalid active debate response");
  }
  return {
    hasActiveDebate: data.hasActiveDebate,
    debateId: data.debateId,
    topic: data.topic,
    status: data.status,
  };
};

// Matchmaking functions
export const joinMatchmaking = async (teamId: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/matchmaking/${teamId}/join`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message || "Failed to join matchmaking"
    );
  }
};

export const leaveMatchmaking = async (teamId: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/matchmaking/${teamId}/leave`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message || "Failed to leave matchmaking"
    );
  }
};

export const getMatchmakingPool =
  async (): Promise<TeamMatchmakingPoolResponse> => {
    const token = getAuthToken();
    const response = await fetch(`${API_BASE_URL}/matchmaking/pool`, {
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      throw new Error("Failed to get matchmaking pool");
    }

    const data = await safeJsonObject<{
      poolSize?: unknown;
      teams?: unknown;
    }>(
      response,
      {}
    );

    if (
      typeof data.poolSize !== "number" ||
      !Array.isArray(data.teams) ||
      !data.teams.every(
        (team) =>
          typeof team === "object" &&
          team !== null &&
          !Array.isArray(team) &&
          typeof team.teamId === "string" &&
          typeof team.teamName === "string" &&
          typeof team.captainId === "string" &&
          typeof team.maxSize === "number" &&
          typeof team.averageElo === "number" &&
          typeof team.membersCount === "number" &&
          typeof team.timestamp === "string"
      )
    ) {
      throw new Error("Invalid matchmaking pool response");
    }

    return {
      poolSize: data.poolSize,
      teams: data.teams as TeamMatchmakingPoolEntry[],
    };
  };

export const getMatchmakingStatus = async (
  teamId: string
): Promise<MatchmakingStatusResponse> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/matchmaking/${teamId}/status`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get matchmaking status");
  }

  const data = await safeJsonObject<{
    matched?: unknown;
    team?: unknown;
    matchId?: unknown;
  }>(response, {});

  if (
    typeof data.matched !== "boolean" ||
    (data.matchId !== undefined && typeof data.matchId !== "string") ||
    (data.team !== undefined && !isTeamShape(data.team))
  ) {
    throw new Error("Invalid matchmaking status response");
  }

  return {
    matched: data.matched,
    team: data.team,
    matchId: data.matchId as string | undefined,
  };
};


