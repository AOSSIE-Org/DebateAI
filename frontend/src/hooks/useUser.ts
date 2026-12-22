import config from "../config/config";
import { safeJsonObject } from "../utils/safeJson";
import { useEffect, useContext } from "react";
import { useAtom } from "jotai";
import { userAtom } from "../state/userAtom";
import { AuthContext } from "../context/authContext";
import { DEFAULT_AVATAR_URL } from "@/constants/avatar";

const USER_CACHE_KEY = "userProfile";
const DEFAULT_RATING = 1500;
const DEFAULT_RD = 350;
const DEFAULT_VOLATILITY = 0.06;

export const useUser = () => {
  const [user, setUser] = useAtom(userAtom);
  const authContext = useContext(AuthContext);

  // Hydrate from localStorage if available
  useEffect(() => {
    if (!user) {
      const cachedUser = localStorage.getItem(USER_CACHE_KEY);
      if (cachedUser) {
        try {
          const parsedUser = JSON.parse(cachedUser);
          setUser(parsedUser);
        } catch (error) {
          console.error("Failed to parse cached user profile:", error);
          localStorage.removeItem(USER_CACHE_KEY);
        }
      }
    }
  }, [user, setUser]);

  useEffect(() => {
    const fetchUserData = async () => {
      const token = authContext?.token || localStorage.getItem("token");
      if (!token || authContext?.loading) return;
      if (user?.email) return;

      try {
        const baseUrl = config.baseUrl || "http://localhost:1313";
        const response = await fetch(`${baseUrl}/user/fetchprofile`, {
          method: "GET",
          headers: { Authorization: `Bearer ${token}` },
        });

        if (!response.ok) {
          throw new Error(`Fetch profile failed with status ${response.status}`);
        }

        const userData = await safeJsonObject<
          Record<string, unknown> & { profile?: unknown }
        >(response, {});
        let profile: Record<string, unknown> = {};
        if (userData.profile !== undefined) {
          if (
            typeof userData.profile !== "object" ||
            userData.profile === null ||
            Array.isArray(userData.profile)
          ) {
            throw new Error("Invalid profile response from the server.");
          }
          profile = userData.profile as Record<string, unknown>;
        }
        const readValue = (key: string) => profile[key] ?? userData[key];
        const readString = (key: string, fallback: string) => {
          const value = readValue(key);
          return typeof value === "string" ? value : fallback;
        };
        const readOptionalString = (key: string) => {
          const value = readValue(key);
          return typeof value === "string" ? value : undefined;
        };
        const readNumber = (key: string, fallback: number) => {
          const value = readValue(key);
          return typeof value === "number" ? value : fallback;
        };
        const email = readValue("email");
        if (typeof email !== "string" || !email.trim()) {
          throw new Error("Invalid profile response from the server.");
        }

        const normalizedUser = {
          id: readOptionalString("id") || readOptionalString("_id"),
          email,
          displayName: readString("displayName", "User"),
          bio: readString("bio", ""),
          rating: readNumber("rating", DEFAULT_RATING),
          rd: readNumber("rd", DEFAULT_RD),
          volatility: readNumber("volatility", DEFAULT_VOLATILITY),
          lastRatingUpdate: readString(
            "lastRatingUpdate",
            new Date().toISOString()
          ),
          avatarUrl: readString("avatarUrl", DEFAULT_AVATAR_URL),
          twitter: readOptionalString("twitter"),
          instagram: readOptionalString("instagram"),
          linkedin: readOptionalString("linkedin"),
          password: "",
          nickname: readString("nickname", "User"),
          isVerified: readValue("isVerified") === true,
          verificationCode: readOptionalString("verificationCode"),
          resetPasswordCode: readOptionalString("resetPasswordCode"),
          createdAt: readString("createdAt", new Date().toISOString()),
          updatedAt: readString("updatedAt", new Date().toISOString()),
        };

        setUser(normalizedUser);
        localStorage.setItem(USER_CACHE_KEY, JSON.stringify(normalizedUser));
      } catch (error) {
        console.error("Failed to fetch user data:", error);
      }
    };

    fetchUserData();
  }, [
    user,
    setUser,
    authContext?.token,
    authContext?.loading,
  ]);

  return {
    user,
    setUser,
    isLoading:
      authContext?.loading ||
      (!user && !!(authContext?.token || localStorage.getItem("token"))),
    isAuthenticated: !!(authContext?.token || localStorage.getItem("token")),
  };
};
