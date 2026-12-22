import config from "../config/config";
import { getAuthToken } from "@/utils/auth";
import { safeJson, safeJsonObject } from "../utils/safeJson";

interface ApiError {
  error?: string;
  message?: string;
}

// Team service for API calls
const API_BASE_URL =
  config.baseUrl?.replace(/\/+$/, "") ?? "http://localhost:1313";

export interface Team {
  id: string;
  name: string;
  code: string;
  captainId: string;
  captainEmail: string;
  members: TeamMember[];
  maxSize: number;
  averageElo: number;
  createdAt: string;
  updatedAt: string;
}

export interface TeamMember {
  userId: string;
  email: string;
  displayName: string;
  avatarUrl?: string;
  elo: number;
  joinedAt: string;
}

export interface TeamMemberProfile {
  id: string;
  email: string;
  displayName: string;
  avatarUrl: string;
  rating: number;
  rd: number;
  bio?: string;
}

export interface TeamDebate {
  id: string;
  team1Id: string;
  team2Id: string;
  team1Name: string;
  team2Name: string;
  topic: string;
  team1Stance: string;
  team2Stance: string;
  status: "waiting" | "active" | "finished";
  result?: string;
  messages: Record<string, unknown>[];
  createdAt: string;
  updatedAt: string;
}

export interface CreateTeamData {
  name: string;
  maxSize?: number; // Optional, defaults to 4
}

export interface CreateTeamDebateData {
  team1Id: string;
  team2Id: string;
  topic: string;
  team1Stance: string;
  team2Stance: string;
}

// Create a new team
export const createTeam = async (data: CreateTeamData): Promise<Team> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify(data),
  });

  if (!response.ok) {
    throw new Error("Failed to create team");
  }

  const team = await safeJsonObject<Team>(response, {} as Team);

  if (!team.id || !team.name || !Array.isArray(team.members)) {
    throw new Error("Invalid team response");
  }

  return team;
};

// Get a team by ID
export const getTeam = async (teamId: string): Promise<Team> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get team");
  }

  const data = await safeJsonObject<Team>(response, {} as Team);

  if (!data.id || !data.name || !Array.isArray(data.members)) {
    throw new Error("Invalid team response");
  }

  return data;
};

// Join a team
export const joinTeam = async (teamId: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}/join`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to join team");
  }
};

// Leave a team
export const leaveTeam = async (teamId: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}/leave`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to leave team");
  }
};

// Get user's teams
export const getUserTeams = async (): Promise<Team[]> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/user/teams`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get user teams");
  }

  const data = await safeJson<unknown>(response, null);

if (
  !Array.isArray(data) ||
  !data.every(
    (team) =>
      typeof team === "object" &&
      team !== null &&
      !Array.isArray(team) &&
      typeof team.id === "string" &&
      typeof team.name === "string" &&
      Array.isArray(team.members)
  )
) {
  throw new Error("Invalid teams response");
}

return data as Team[];
};

// Get available teams
export const getAvailableTeams = async (): Promise<Team[]> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/available`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get available teams");
  }

  const data = await safeJson<unknown>(response, null);

  if (
    !Array.isArray(data) ||
    !data.every(
      (team) =>
        typeof team === "object" &&
        team !== null &&
        !Array.isArray(team) &&
        typeof team.id === "string" &&
        typeof team.name === "string" &&
        Array.isArray(team.members)
    )
  ) {
    throw new Error("Invalid available teams response");
  }

  return data as Team[];
};

// Create a team debate
export const createTeamDebate = async (
  data: CreateTeamDebateData
): Promise<TeamDebate> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/team-debates/`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify(data),
  });

  if (!response.ok) {
    throw new Error("Failed to create team debate");
  }

  const debate = await safeJsonObject<TeamDebate>(
  response,
  {} as TeamDebate
);

if (!debate.id || !debate.topic || !Array.isArray(debate.messages)) {
  throw new Error("Invalid team debate response");
}

return debate;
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
    throw new Error("Failed to get team debate");
  }

  const data = await safeJsonObject<TeamDebate>(response, {} as TeamDebate);

if (!data.id || !data.topic || !Array.isArray(data.messages)) {
  throw new Error("Invalid team debate response");
}

return data;
};

// Get team debates for a team
export const getTeamDebates = async (
  teamId: string
): Promise<TeamDebate[]> => {
  const token = getAuthToken();
  const response = await fetch(
    `${API_BASE_URL}/team-debates/team/${teamId}`,
    {
      headers: {
        Authorization: `Bearer ${token}`,
      },
    }
  );

  if (!response.ok) {
    throw new Error("Failed to get team debates");
  }

  const data = await safeJson<unknown>(response, null);

if (
  !Array.isArray(data) ||
  !data.every(
    (debate) =>
      typeof debate === "object" &&
      debate !== null &&
      !Array.isArray(debate) &&
      typeof debate.id === "string" &&
      typeof debate.topic === "string" &&
      Array.isArray(debate.messages)
  )
) {
  throw new Error("Invalid team debates response");
}

return data as TeamDebate[];
};

// Add team message
export const addTeamMessage = async (
  debateId: string,
  message: string,
  phase: string
): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(
    `${API_BASE_URL}/team-debates/${debateId}/messages`,
    {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ message, phase }),
    }
  );

  if (!response.ok) {
    throw new Error("Failed to add team message");
  }
};

// Add team chat message
export const addTeamChatMessage = async (
  teamId: string,
  message: string
): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/team-chat/${teamId}/messages`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ message }),
  });

  if (!response.ok) {
    throw new Error("Failed to add team chat message");
  }
};

// Get team chat messages
export const getTeamChatMessages = async (
  teamId: string
): Promise<Record<string, unknown>[]> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/team-chat/${teamId}/messages`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get team chat messages");
  }

  const data = await safeJson<unknown>(response, null);

  if (
    !Array.isArray(data) ||
    !data.every(
      (item) => typeof item === "object" && item !== null && !Array.isArray(item)
    )
  ) {
    throw new Error("Invalid team chat messages response");
  }

  return data as Record<string, unknown>[];
};

// Remove member from team
export const removeMember = async (teamId: string, memberId: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}/members/${memberId}`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message || "Request failed"
    );
    }
};

// Delete team
export const deleteTeam = async (teamId: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
  throw new Error(
    error.error || error.message || "Request failed"
  );
    }
};

// Get team member profile
export const getTeamMemberProfile = async (
  memberId: string
): Promise<TeamMemberProfile> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/members/${memberId}`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get member profile");
  }

  const profile = await safeJsonObject<TeamMemberProfile>(
    response,
    {} as TeamMemberProfile
  );
  if (
    typeof profile.id !== "string" ||
    typeof profile.email !== "string" ||
    typeof profile.displayName !== "string" ||
    typeof profile.avatarUrl !== "string" ||
    typeof profile.rating !== "number" ||
    typeof profile.rd !== "number"
  ) {
    throw new Error("Invalid team member profile response");
  }
  return profile;
};

// Update team name
export const updateTeamName = async (teamId: string, newName: string): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}/name`, {
    method: "PUT",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ name: newName }),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(
      error.error || error.message || "Request failed"
    );
  }
};

// Get team by code
export const getTeamByCode = async (code: string): Promise<Team> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/code/${code}`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error("Failed to get team by code");
  }

  const data = await safeJsonObject<Team>(response, {} as Team);

  if (!data.id || !data.name || !Array.isArray(data.members)) {
    throw new Error("Invalid team response");
  }

  return data;
};

// Update team size
export const updateTeamSize = async (teamId: string, maxSize: number): Promise<void> => {
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}/teams/${teamId}/size`, {
    method: "PUT",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ maxSize }),
  });

  if (!response.ok) {
   const error = await safeJsonObject<ApiError>(response, {});
throw new Error(
  error.error || error.message || "Request failed"
);
  }
};

export const transferTeamCaptain = async (
  teamId: string,
  newCaptainId: string
): Promise<void> => {
  const token = getAuthToken();

  const response = await fetch(
    `${API_BASE_URL}/teams/${teamId}/captain`,
    {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ newCaptainId }),
    }
  );

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});

    throw new Error(
      error.error ||
        error.message ||
        "Failed to transfer captaincy. Please try again."
    );
  }
};