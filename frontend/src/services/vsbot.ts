
import config from "../config/config";
import { getAuthToken } from "@/utils/auth";
import { safeJsonObject } from "@/utils/safeJson";

const baseURL =
  config.baseUrl ??
  (import.meta.env.DEV ? "http://localhost:1313" : undefined);

if (!baseURL) {
  throw new Error("VITE_BASE_URL is not set. Define it in your frontend .env file.");
}

interface ApiError {
  error?: string;
  message?: string;
}

type BackendPhaseTiming = {
  name: string;
  userTime: number;
  botTime: number;
};

export type DebateMessage = {
  sender: "User" | "Bot" | "Judge";
  text: string;
  phase?: string;
};

export type PhaseTiming = {
  name: string;
  time: number;
};

export type DebateRequest = {
  botLevel: string;
  topic: string;
  history: DebateMessage[];
  botName: string;
  stance: string;
  phaseTimings?: PhaseTiming[];
  context?: string;
};

export type DebateResponse = {
  debateId: string;
  botName: string;
  botLevel: string;
  topic: string;
  stance: string;
  phaseTimings?: PhaseTiming[];
};

export type JudgeRequest = {
  history: DebateMessage[];
  userId: string;
};

export type JudgeResponse = {
  result: string;
};

type CreateDebateResponse = Omit<DebateResponse, "phaseTimings"> & {
  phaseTimings?: BackendPhaseTiming[];
};

const getApiError = async (
  response: Response,
  fallback: string
): Promise<Error> => {
  const error = await safeJsonObject<ApiError>(response, {});
  return new Error(
    error.error || error.message || `${fallback} (HTTP ${response.status})`
  );
};

export const createDebate = async (
  data: DebateRequest
): Promise<DebateResponse> => {
  const token = getAuthToken();

  const payload = {
    ...data,
    phaseTimings: data.phaseTimings?.map((pt) => ({
      name: pt.name,
      userTime: pt.time,
      botTime: pt.time,
    })),
  };

  const response = await fetch(`${baseURL}/vsbot/create`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    credentials: "include",
    body: JSON.stringify(payload),
  });

  if (!response.ok) {
    throw await getApiError(response, "Failed to create debate");
  }

  const result = await safeJsonObject<CreateDebateResponse>(response, {
    debateId: "",
    botName: "",
    botLevel: "",
    topic: "",
    stance: "",
  });

  if (
    !result.debateId ||
    !result.botName ||
    !result.botLevel ||
    !result.topic ||
    !result.stance ||
    (result.phaseTimings !== undefined &&
      (!Array.isArray(result.phaseTimings) ||
        !result.phaseTimings.every(
          (timing) =>
            typeof timing === "object" &&
            timing !== null &&
            !Array.isArray(timing) &&
            typeof timing.name === "string" &&
            typeof timing.userTime === "number"
        )))
  ) {
    throw new Error("Invalid response received while creating debate.");
  }

  return {
    ...result,
    phaseTimings: result.phaseTimings?.map((pt) => ({
      name: pt.name,
      time: pt.userTime,
    })),
  };
};

export const sendDebateMessage = async (
  data: DebateRequest
): Promise<{ response: string }> => {
  const token = getAuthToken();

  const response = await fetch(`${baseURL}/vsbot/debate`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    credentials: "include",
    body: JSON.stringify(data),
  });

  if (!response.ok) {
    throw await getApiError(response, "Failed to send debate message");
  }

  const result = await safeJsonObject<{ response?: string }>(response, {});

  if (typeof result.response !== "string" || !result.response.trim()) {
    throw new Error("Invalid response received from the debate bot.");
  }

  return { response: result.response };
};

export const concedeDebate = async (
  debateId: string,
  history: DebateMessage[] = []
): Promise<void> => {
  const token = getAuthToken();

  const response = await fetch(`${baseURL}/vsbot/concede`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    credentials: "include",
    body: JSON.stringify({ debateId, history }),
  });

  if (!response.ok) {
    throw await getApiError(response, "Failed to concede debate");
  }
};

export const judgeDebate = async (
  data: JudgeRequest
): Promise<JudgeResponse> => {
  const token = getAuthToken();

  const response = await fetch(`${baseURL}/vsbot/judge`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    credentials: "include",
    body: JSON.stringify(data),
  });

  if (!response.ok) {
    throw await getApiError(response, "Failed to judge debate");
  }

  const result = await safeJsonObject<{ result?: string }>(response, {});

  if (typeof result.result !== "string" || !result.result.trim()) {
    throw new Error("Invalid response received from the debate judge.");
  }

  return { result: result.result };
};
