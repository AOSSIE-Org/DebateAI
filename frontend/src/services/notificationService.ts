import config from "../config/config";
import { safeJson } from "../utils/safeJson";
const API_URL = config.baseUrl || 'http://localhost:1313';

export interface Notification {
  id: string;
  userId: string;
  type: 'comment' | 'badge' | 'tournament' | 'leaderboard' | 'system';
  title: string;
  message: string;
  link?: string;
  isRead: boolean;
  createdAt: string;
}

export const getNotifications = async (): Promise<Notification[]> => {
  const token = localStorage.getItem("token");
  if (!token) return [];

  const response = await fetch(`${API_URL}/notifications`, {
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!response.ok) {
    throw new Error(`Failed to fetch notifications (${response.status})`);
  }

  const data = await safeJson<unknown>(response, null);
  if (
    !Array.isArray(data) ||
    !data.every(
      (notification) =>
        typeof notification === "object" &&
        notification !== null &&
        !Array.isArray(notification) &&
        typeof notification.id === "string" &&
        typeof notification.userId === "string" &&
        typeof notification.title === "string" &&
        typeof notification.message === "string" &&
        typeof notification.isRead === "boolean" &&
        typeof notification.createdAt === "string"
    )
  ) {
    throw new Error("Invalid notifications response from server");
  }

  return data as Notification[];
};

export const markNotificationAsRead = async (id: string): Promise<void> => {
  const token = localStorage.getItem('token');
  if (!token) return;
  
  const response = await fetch(`${API_URL}/notifications/${id}/read`, {
    method: 'PUT',
    headers: { Authorization: `Bearer ${token}` }
  });
  if (!response.ok) {
    throw new Error(`Failed to mark notification as read (${response.status})`);
  }
};

export const markAllNotificationsAsRead = async (): Promise<void> => {
  const token = localStorage.getItem('token');
  if (!token) return;
  
  const response = await fetch(`${API_URL}/notifications/read-all`, {
    method: 'PUT',
    headers: { Authorization: `Bearer ${token}` }
  });
  if (!response.ok) {
    throw new Error(`Failed to mark notifications as read (${response.status})`);
  }
};

export const deleteNotification = async (id: string): Promise<void> => {
  const token = localStorage.getItem('token');
  if (!token) return;
  
  const response = await fetch(`${API_URL}/notifications/${id}`, {
    method: 'DELETE',
    headers: { Authorization: `Bearer ${token}` }
  });
  if (!response.ok) {
    throw new Error(`Failed to delete notification (${response.status})`);
  }
};
