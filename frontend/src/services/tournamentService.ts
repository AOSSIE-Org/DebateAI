import config from "../config/config";
import { getAuthToken } from "@/utils/auth";
import { safeJsonObject } from "../utils/safeJson";

const API_BASE_URL =
  config.baseUrl?.replace(/\/+$/, "") ?? "http://localhost:1313";

export interface TournamentParticipant {
  userId: string;
  name: string;
  stance: "for" | "against";
}

export interface CreateTournamentData {
  topic: string;
  description: string;
  moderatorName: string;
  visibility: "public" | "private";
  stance: "for" | "against";
  minParticipants: number;
  maxParticipants: number;
  startType: "direct" | "scheduled";
  scheduleAt?: string;
}

export interface CreatedTournament {
  id: string;
  hostId: string;
  moderatorName: string;
  topic: string;
  description: string;
  visibility: "public" | "private";
  status: "upcoming" | "live" | "completed";
  minParticipants: number;
  maxParticipants: number;
  participants: TournamentParticipant[];
  inviteCode?: string;
  scheduleAt?: string;
  createdAt: string;
}

interface ApiError {
  error?: string;
  message?: string;
}

export const createTournament = async (
  tournament: CreateTournamentData
): Promise<CreatedTournament> => {
  const token = getAuthToken();

  if (!token) {
    throw new Error("Please sign in before creating a tournament.");
  }

  const response = await fetch(`${API_BASE_URL}/tournaments`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify(tournament),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});

    throw new Error(
      error.error ||
        error.message ||
        `Tournament creation failed (${response.status}).`
    );
  }

  const data = await safeJsonObject<CreatedTournament>(
    response,
    {} as CreatedTournament
  );

  if (
    !data.id ||
    !data.topic ||
    !data.hostId ||
    !Array.isArray(data.participants)
  ) {
    throw new Error(
      "Server returned an invalid response. Please try again."
    );
  }

  return data;
};