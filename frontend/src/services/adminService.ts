import config from "../config/config";
import { safeJsonObject } from "../utils/safeJson";
interface ApiError {
  error?: string;
  message?: string;
}
const baseURL =
  config.baseUrl ??
  (import.meta.env.DEV ? "http://localhost:1313" : undefined);
if (!baseURL) {
  throw new Error("VITE_BASE_URL is not set. Define it in your frontend .env file.");
}

export interface Admin {
  id: string;
  email: string;
  name: string;
  role: 'admin' | 'moderator';
}

export interface AdminAuthResponse {
  message: string;
  accessToken: string;
  admin: Admin;
}

export interface Debate {
  id: string;
  userId: string;
  email: string;
  topic: string;
  result: string;
  date: string;
  opponentEmail?: string;
}

export interface Comment {
  id: string;
  type: string;
  content: string;
  userId: string;
  userEmail: string;
  displayName: string;
  debateId?: string;
  teamId?: string;
  createdAt: string;
  isDeleted: boolean;
}

export interface Analytics {
  totalDebates: number;
  activeUsers: number;
  totalComments: number;
  totalUsers: number;
  debatesToday: number;
  commentsToday: number;
  newUsersToday: number;
  timestamp: string;
}

export interface AnalyticsSnapshot {
  id: string;
  timestamp: string;
  totalDebates: number;
  activeUsers: number;
  totalComments: number;
  totalUsers: number;
  debatesToday: number;
  commentsToday: number;
  newUsersToday: number;
}

export interface AdminActionLog {
  id: string;
  adminId: string;
  adminEmail: string;
  action: string;
  resourceType: string;
  resourceId: string;
  ipAddress: string;
  userAgent: string;
  deviceInfo: string;
  timestamp: string;
  details?: Record<string, unknown>;
}

// Admin Authentication
// Note: Admin signup is disabled - credentials must be added manually to the database
export const adminLogin = async (
  email: string,
  password: string
): Promise<AdminAuthResponse> => {
  const response = await fetch(`${baseURL}/admin/login`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ email, password }),
  });

  if (!response.ok) {
    const error = await safeJsonObject<ApiError>(response, {});
    throw new Error(error.error || error.message || "Failed to login");
  }

  const data = await safeJsonObject<AdminAuthResponse>(response, {
    message: "",
    accessToken: "",
    admin: {} as Admin,
  });

  if (
    typeof data.accessToken !== "string" ||
    !data.accessToken ||
    !data.admin ||
    typeof data.admin !== "object" ||
    typeof data.admin.id !== "string"
  ) {
    throw new Error("Invalid admin login response from server");
  }

  return data;
};

// Analytics
export const getAnalytics = async (token: string): Promise<Analytics> => {
  const response = await fetch(`${baseURL}/admin/analytics`, {
    method: "GET",
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!response.ok) {
    throw new Error("Failed to fetch analytics");
  }

  const data = await safeJsonObject<Analytics>(response, {} as Analytics);

  if (
    typeof data.totalDebates !== "number" ||
    typeof data.activeUsers !== "number" ||
    typeof data.totalComments !== "number" ||
    typeof data.totalUsers !== "number" ||
    typeof data.timestamp !== "string"
  ) {
    throw new Error("Invalid analytics response from server");
  }

  return data;
};

export const getAnalyticsHistory = async (
  token: string,
  days: number = 7
): Promise<{ snapshots: AnalyticsSnapshot[]; days: number }> => {
  const response = await fetch(
    `${baseURL}/admin/analytics/history?days=${days}`,
    {
      method: "GET",
      headers: { Authorization: `Bearer ${token}` },
    }
  );

  if (!response.ok) {
    throw new Error("Failed to fetch analytics history");
  }

  const data = await safeJsonObject<{
    snapshots?: AnalyticsSnapshot[];
    days?: number;
  }>(response, {});

  if (!Array.isArray(data.snapshots) || typeof data.days !== "number") {
    throw new Error("Invalid analytics history response from server");
  }

  return { snapshots: data.snapshots, days: data.days };
};

// Debates
export const getDebates = async (
  token: string,
  page: number = 1,
  limit: number = 20
): Promise<{ debates: Debate[]; total: number; page: number; limit: number }> => {
  const response = await fetch(
    `${baseURL}/admin/debates?page=${page}&limit=${limit}`,
    {
      method: "GET",
      headers: { Authorization: `Bearer ${token}` },
    }
  );

  if (!response.ok) {
    throw new Error("Failed to fetch debates");
  }

  const data = await safeJsonObject<{
    debates?: unknown;
    total?: unknown;
    page?: unknown;
    limit?: unknown;
  }>(response, {});

  if (
    !Array.isArray(data.debates) ||
    typeof data.total !== "number" ||
    typeof data.page !== "number" ||
    typeof data.limit !== "number"
  ) {
    throw new Error("Invalid debates response from server");
  }

  return {
    debates: data.debates as Debate[],
    total: data.total,
    page: data.page,
    limit: data.limit,
  };
};

export const deleteDebate = async (
  token: string,
  debateId: string
): Promise<void> => {
  const response = await fetch(`${baseURL}/admin/debates/${debateId}`, {
    method: 'DELETE',
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });
  if (!response.ok) {
    throw new Error('Failed to delete debate');
  }
};

export const bulkDeleteDebates = async (
  token: string,
  ids: string[]
): Promise<void> => {
  const response = await fetch(`${baseURL}/admin/debates/bulk`, {
    method: 'DELETE',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ ids }),
  });
  if (!response.ok) {
    throw new Error('Failed to delete debates');
  }
};

// Comments
export const getComments = async (
  token: string,
  page: number = 1,
  limit: number = 20
): Promise<{ comments: Comment[]; total: number; page: number; limit: number }> => {
  const response = await fetch(
    `${baseURL}/admin/comments?page=${page}&limit=${limit}`,
    {
      method: "GET",
      headers: { Authorization: `Bearer ${token}` },
    }
  );

  if (!response.ok) {
    throw new Error("Failed to fetch comments");
  }

  const data = await safeJsonObject<{
    comments?: unknown;
    total?: unknown;
    page?: unknown;
    limit?: unknown;
  }>(response, {});

  if (
    !Array.isArray(data.comments) ||
    typeof data.total !== "number" ||
    typeof data.page !== "number" ||
    typeof data.limit !== "number"
  ) {
    throw new Error("Invalid comments response from server");
  }

  return {
    comments: data.comments as Comment[],
    total: data.total,
    page: data.page,
    limit: data.limit,
  };
};

export const deleteComment = async (
  token: string,
  commentId: string,
  type: string
): Promise<void> => {
  const response = await fetch(
    `${baseURL}/admin/comments/${commentId}?type=${type}`,
    {
      method: 'DELETE',
      headers: {
        Authorization: `Bearer ${token}`,
      },
    }
  );
  if (!response.ok) {
    throw new Error('Failed to delete comment');
  }
};

export const bulkDeleteComments = async (
  token: string,
  ids: string[],
  type: string
): Promise<void> => {
  const response = await fetch(`${baseURL}/admin/comments/bulk`, {
    method: 'DELETE',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ ids, type }),
  });
  if (!response.ok) {
    throw new Error('Failed to delete comments');
  }
};

// Admin Action Logs
export const getAdminActionLogs = async (
  token: string,
  page: number = 1,
  limit: number = 50
): Promise<{
  logs: AdminActionLog[];
  total: number;
  page: number;
  limit: number;
}> => {
  const response = await fetch(
    `${baseURL}/admin/logs?page=${page}&limit=${limit}`,
    {
      method: "GET",
      headers: { Authorization: `Bearer ${token}` },
    }
  );

  if (!response.ok) {
    throw new Error("Failed to fetch admin logs");
  }

  const data = await safeJsonObject<{
    logs?: unknown;
    total?: unknown;
    page?: unknown;
    limit?: unknown;
  }>(response, {});

  if (
    !Array.isArray(data.logs) ||
    typeof data.total !== "number" ||
    typeof data.page !== "number" ||
    typeof data.limit !== "number"
  ) {
    throw new Error("Invalid admin logs response from server");
  }

  return {
    logs: data.logs as AdminActionLog[],
    total: data.total,
    page: data.page,
    limit: data.limit,
  };
};

