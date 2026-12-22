
import config from "../config/config";
import { getAuthToken } from "@/utils/auth";
import { safeJsonObject } from "../utils/safeJson";

const API_BASE_URL = config.baseUrl || "http://localhost:1313";

export interface SavedDebateTranscript {
  id: string;
  userId: string;
  email: string;
  debateType: "user_vs_bot" | "user_vs_user";
  topic: string;
  opponent: string;
  result: "win" | "loss" | "draw" | "pending";
  messages: Array<{
    sender: string;
    text: string;
    phase?: string;
  }>;
  transcripts?: Record<string, string>;
  createdAt: string;
  updatedAt: string;
}

export interface SaveTranscriptRequest {
  debateType: "user_vs_bot" | "user_vs_user";
  topic: string;
  opponent: string;
  result?: string;
  messages: Array<{
    sender: string;
    text: string;
    phase?: string;
  }>;
  transcripts?: Record<string, string>;
}

export interface DebateStats {
  totalDebates: number;
  wins: number;
  losses: number;
  draws: number;
  winRate: number;
  recentDebates: Array<{
    topic: string;
    result: "win" | "loss" | "draw" | "pending";
    opponent: string;
    debateType: "user_vs_bot" | "user_vs_user";
    date: string;
    eloChange?: number;
  }>;
}

interface ApiError {
  error?: string;
  message?: string;
}

interface MessageResponse {
  message: string;
}

export const transcriptService = {
  async saveTranscript(
    data: SaveTranscriptRequest
  ): Promise<{ message: string }> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/save-transcript`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify(data),
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error ||
          error.message ||
          response.statusText ||
          "Request failed"
      );
    }

    const result = await safeJsonObject<MessageResponse>(response, {
      message: "",
    });

    if (typeof result.message !== "string" || !result.message) {
      throw new Error("Invalid save transcript response");
    }

    return result;
  },

  async getUserTranscripts(): Promise<SavedDebateTranscript[]> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/transcripts`, {
      method: "GET",
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error || error.message || "Failed to fetch transcripts"
      );
    }

    const data = await safeJsonObject<{
      transcripts: SavedDebateTranscript[];
    }>(response, { transcripts: [] });

    if (!Array.isArray(data.transcripts)) {
      throw new Error("Invalid transcripts response");
    }

    return data.transcripts;
  },

  async getTranscriptById(id: string): Promise<SavedDebateTranscript> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/transcript/${id}`, {
      method: "GET",
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error || error.message || "Failed to fetch transcript"
      );
    }

    const data = await safeJsonObject<{
      transcript: SavedDebateTranscript | null;
    }>(response, { transcript: null });

    if (!data.transcript || typeof data.transcript.id !== "string") {
      throw new Error("Invalid transcript response");
    }

    return data.transcript;
  },

  async deleteTranscript(id: string): Promise<{ message: string }> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/transcript/${id}`, {
      method: "DELETE",
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error || error.message || "Failed to delete transcript"
      );
    }

    const result = await safeJsonObject<MessageResponse>(response, {
      message: "",
    });

    if (typeof result.message !== "string" || !result.message) {
      throw new Error("Invalid delete transcript response");
    }

    return result;
  },

  async createTestTranscript(): Promise<{ message: string }> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/create-test-transcript`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error || error.message || "Failed to create test transcript"
      );
    }

    const result = await safeJsonObject<MessageResponse>(response, {
      message: "",
    });

    if (typeof result.message !== "string" || !result.message) {
      throw new Error("Invalid test transcript response");
    }

    return result;
  },

  async createTestBotDebate(): Promise<{ message: string }> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/create-test-bot-debate`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error || error.message || "Failed to create test bot debate"
      );
    }

    const result = await safeJsonObject<MessageResponse>(response, {
      message: "",
    });

    if (typeof result.message !== "string" || !result.message) {
      throw new Error("Invalid test bot debate response");
    }

    return result;
  },

  async getDebateStats(): Promise<DebateStats> {
    const token = getAuthToken();

    if (!token) {
      throw new Error("Authentication token not found");
    }

    const response = await fetch(`${API_BASE_URL}/debate-stats`, {
      method: "GET",
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    if (!response.ok) {
      const error = await safeJsonObject<ApiError>(response, {});
      throw new Error(
        error.error || error.message || "Failed to fetch debate stats"
      );
    }

    const data = await safeJsonObject<{
      stats: DebateStats | null;
    }>(response, { stats: null });

    if (
      !data.stats ||
      typeof data.stats.totalDebates !== "number" ||
      !Array.isArray(data.stats.recentDebates)
    ) {
      throw new Error("Invalid debate statistics response");
    }

    return data.stats;
  },
};
