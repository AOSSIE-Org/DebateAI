import { getServer, isOfficial } from '@/lib/server';
import {
  createContext,
  useState,
  useEffect,
  useCallback,
  useRef,
  ReactNode,
} from 'react';
import { useNavigate } from 'react-router-dom';
import { useSetAtom } from 'jotai';
import { userAtom } from '@/state/userAtom';
import type { User } from '@/types/user';
import { DEFAULT_AVATAR_URL } from '@/constants/avatar';
import { safeJsonObject } from '@/utils/safeJson';

type AuthApiResponse = {
  error?: string;
  message?: string;
  code?: string;
  accessToken?: string;
  retryAfterSeconds?: number;
  user?: unknown;
  profile?: unknown;
};

type UserMessageError = Error & {
  userMessage?: string;
};

function getErrorMessage(error: unknown): string {
  if (error instanceof Error) {
    return (error as UserMessageError).userMessage || error.message;
  }

  if (typeof error === 'string') {
    return error;
  }

  return 'An unexpected error occurred';
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function normalizeAuthUser(
  userData: unknown,
  fallbackEmail: string,
  defaultRating: number,
  verified = false,
  fallbackDisplayName = 'User'
): User {
  if (userData !== undefined && userData !== null && !isRecord(userData)) {
    throw new Error('The server returned an invalid user profile.');
  }
  const profile = isRecord(userData) ? userData : {};
  const readString = (key: string, fallback: string) =>
    typeof profile[key] === 'string' ? profile[key] as string : fallback;
  const readOptionalString = (key: string) =>
    typeof profile[key] === 'string' ? profile[key] as string : undefined;
  const readNumber = (key: string, fallback: number) =>
    typeof profile[key] === 'number' && Number.isFinite(profile[key])
      ? profile[key] as number
      : fallback;

  return {
    id: readOptionalString('id') || readOptionalString('_id'),
    email: readString('email', fallbackEmail) || fallbackEmail,
    displayName:
      readString('displayName', fallbackDisplayName) || fallbackDisplayName,
    bio: readString('bio', ''),
    rating: readNumber('rating', defaultRating) || defaultRating,
    rd: readNumber('rd', 350) || 350,
    volatility: readNumber('volatility', 0.06) || 0.06,
    lastRatingUpdate: readString(
      'lastRatingUpdate',
      new Date().toISOString()
    ),
    avatarUrl: readString('avatarUrl', DEFAULT_AVATAR_URL) || DEFAULT_AVATAR_URL,
    twitter: readOptionalString('twitter') || undefined,
    instagram: readOptionalString('instagram') || undefined,
    linkedin: readOptionalString('linkedin') || undefined,
    password: '',
    nickname:
      readString('nickname', fallbackDisplayName) || fallbackDisplayName,
    isVerified: verified || profile.isVerified === true,
    verificationCode: readOptionalString('verificationCode'),
    resetPasswordCode: readOptionalString('resetPasswordCode'),
    createdAt: readString('createdAt', new Date().toISOString()),
    updatedAt: readString('updatedAt', new Date().toISOString()),
  };
}

const USER_CACHE_KEY = 'userProfile';

const safeAuthFetch = async (
  endpoint: string,
  init?: RequestInit
): Promise<Response> => {
  const base = getServer();
  if (!base) {
    const msg =
      'The custom server URL is invalid. Fix it, or switch to the official server.';
    throw Object.assign(new Error(msg), { userMessage: msg });
  }
  const cleanBase = base.replace(/\/+$/, '');
  const cleanEndpoint = endpoint.replace(/^\/+/, '');
  try {
    return await fetch(`${cleanBase}/${cleanEndpoint}`, init);
  } catch (err: unknown) {
    if (!isOfficial() && base && err instanceof Error) {
      try {
        Object.assign(err, {
          userMessage: `Couldn't reach ${
            new URL(base).host
          }. Check the server URL and try again.`,
        });
      } catch {
        // Keep the original network error if the URL cannot be parsed.
      }
    }
    throw err;
  }
};

interface AuthContextType {
  token: string | null;
  isAuthenticated: boolean;
  loading: boolean;
  error: string | null;
  handleError: (error: unknown) => void;
  clearError: () => void;
  login: (email: string, password: string) => Promise<void>;
  logout: () => void;
  signup: (email: string, password: string) => Promise<void>;
  verifyEmail: (email: string, code: string) => Promise<void>;
  forgotPassword: (email: string) => Promise<void>;
  confirmForgotPassword: (
    email: string,
    code: string,
    newPassword: string
  ) => Promise<void>;
  googleLogin: (idToken: string) => Promise<void>;
  resendVerification: (email: string) => Promise<string>;
}

export const AuthContext = createContext<AuthContextType | undefined>(
  undefined
);

export const AuthProvider = ({ children }: { children: ReactNode }) => {
  const [token, setToken] = useState<string | null>(
    localStorage.getItem('token')
  );
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const navigate = useNavigate();
  const setUser = useSetAtom(userAtom);
  const currentRequest = useRef(0);

  const clearError = useCallback(() => {
    setError(null);
  }, []);

  const handleError = useCallback((error: unknown) => {
    setError(getErrorMessage(error));
  }, []);

  const logout = useCallback(() => {
    ++currentRequest.current;
    setError(null);
    setToken(null);
    localStorage.removeItem('token');
    localStorage.removeItem(USER_CACHE_KEY);
    setUser(null);
    navigate('/auth');
  }, [navigate, setUser]);

  const setAuthenticatedSession = useCallback((accessToken: string) => {
    // Guard against a missing/invalid token: if a successful response fails to
    // parse, accessToken can be undefined, which would persist "undefined" and
    // later send `Bearer undefined`. Reject it here, covering all callers.
    if (!accessToken) return;
    ++currentRequest.current;
    setToken(accessToken);
    localStorage.setItem('token', accessToken);
  }, []);

  const verifyToken = useCallback(async () => {
    const requestId = ++currentRequest.current;

    const storedToken = localStorage.getItem('token');
    if (!storedToken) return;

    try {
      const response = await safeAuthFetch('/verifyToken', {
        method: 'POST',
        headers: { Authorization: `Bearer ${storedToken}` },
      });

      // ignore if outdated
      if (requestId !== currentRequest.current) return;

      if (!response.ok) {
        if (response.status !== 400 && response.status !== 401) {
          console.error(
            `Token verification failed with status ${response.status}`
          );
          return;
        }

        localStorage.removeItem('token');
        setToken(null);
        setUser(null);
        navigate('/auth');
        return;
      }

      setToken(storedToken);

      const userResponse = await safeAuthFetch('/user/fetchprofile', {
        method: 'GET',
        headers: { Authorization: `Bearer ${storedToken}` },
      });

      // ignore if outdated
      if (requestId !== currentRequest.current) return;

      if (userResponse.ok) {
        const responseData = await safeJsonObject<AuthApiResponse>(
          userResponse,
          {}
        );

        // ignore if outdated
        if (requestId !== currentRequest.current) return;

        const userData = responseData.profile;
        if (
          !isRecord(userData) ||
          typeof userData.email !== 'string' ||
          !userData.email.trim()
        ) {
          console.warn('The server returned an invalid user profile.');
          localStorage.removeItem('token');
          localStorage.removeItem(USER_CACHE_KEY);
          setToken(null);
          setUser(null);
          navigate('/auth');
          return;
        }

        const normalizedUser = normalizeAuthUser(
          userData,
          userData.email,
          1500
        );

        // final safety check
        if (requestId !== currentRequest.current) return;

        setUser(normalizedUser);
        localStorage.setItem(USER_CACHE_KEY, JSON.stringify(normalizedUser));
      }
    } catch (error) {
      if (requestId !== currentRequest.current) return;
      console.error('Failed to verify saved authentication token:', error);
    }
  }, [navigate, setUser]);

  useEffect(() => {
    verifyToken();
  }, [verifyToken]);

  const login = async (email: string, password: string) => {
    setLoading(true);
    setError(null);
    try {
      const response = await safeAuthFetch('/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
      });

      const data = await safeJsonObject<AuthApiResponse>(response, {});
      if (!response.ok) {
        const message = data.error || data.message || 'Login failed';
        const err = new Error(message) as Error & { code?: string };
        if (data.code === 'EMAIL_NOT_VERIFIED') {
          err.code = 'EMAIL_NOT_VERIFIED';
        }
        throw err;
      }

      if (typeof data.accessToken !== 'string' || !data.accessToken.trim()) {
        throw new Error(
          'The server returned an invalid login response. Please try again.'
        );
      }

      const normalizedUser = normalizeAuthUser(data.user, email, 1500);
      setAuthenticatedSession(data.accessToken);
      setUser(normalizedUser);
      localStorage.setItem(USER_CACHE_KEY, JSON.stringify(normalizedUser));
      navigate('/');
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  const signup = async (email: string, password: string) => {
    setLoading(true);
    setError(null);
    try {
      const response = await safeAuthFetch('/signup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
      });

      if (!response.ok) {
        const data = await safeJsonObject<AuthApiResponse>(response, {});
        throw new Error(data.error || data.message || 'Signup failed');
      }
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  const verifyEmail = async (email: string, code: string) => {
    setLoading(true);
    setError(null);
    try {
      const response = await safeAuthFetch('/verifyEmail', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, confirmationCode: code }),
      });

      const data = await safeJsonObject<AuthApiResponse>(response, {});
      if (!response.ok) {
        throw new Error(data.error || data.message || 'Verification failed');
      }

      // User is now verified and logged in
      if (data.accessToken) {
        if (typeof data.accessToken !== 'string' || !data.accessToken.trim()) {
          throw new Error(
            'The server returned an invalid login response. Please try again.'
          );
        }

        const normalizedUser = normalizeAuthUser(data.user, email, 1200, true);
        setAuthenticatedSession(data.accessToken);
        setUser(normalizedUser);
        localStorage.setItem(USER_CACHE_KEY, JSON.stringify(normalizedUser));
        navigate('/');
      }
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  const forgotPassword = async (email: string) => {
    setLoading(true);
    setError(null);
    try {
      const response = await safeAuthFetch('/forgotPassword', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email }),
      });

      if (!response.ok) {
        const data = await safeJsonObject<AuthApiResponse>(response, {});
        throw new Error(data.error || data.message || 'Password reset failed');
      }
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  const resendVerification = async (email: string): Promise<string> => {
    setLoading(true);
    try {
      const response = await safeAuthFetch('/resendVerification', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email }),
      });

      const data = await safeJsonObject<AuthApiResponse>(response, {});
      if (!response.ok) {
        const message = data.error || data.message || 'Failed to resend code';
        const err = new Error(message) as Error & {
          retryAfterSeconds?: number;
        };
        if (typeof data.retryAfterSeconds === 'number') {
          err.retryAfterSeconds = data.retryAfterSeconds;
        }
        throw err;
      }
      setError(null);
      return data.message || 'A new code has been sent to your email.';
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  const confirmForgotPassword = async (
    email: string,
    code: string,
    newPassword: string
  ) => {
    setLoading(true);
    setError(null);
    try {
      const response = await safeAuthFetch('/confirmForgotPassword', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, code, newPassword }),
      });

      if (!response.ok) {
        const data = await safeJsonObject<AuthApiResponse>(response, {});
        throw new Error(data.error || data.message || 'Password update failed');
      }
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  const googleLogin = async (idToken: string) => {
    setLoading(true);
    setError(null);
    try {
      const response = await safeAuthFetch('/googleLogin', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ idToken }),
      });

      const data = await safeJsonObject<AuthApiResponse>(response, {});
      if (!response.ok)
        throw new Error(data.error || data.message || 'Google login failed');

      if (typeof data.accessToken !== 'string' || !data.accessToken.trim()) {
        throw new Error(
          'The server returned an invalid login response. Please try again.'
        );
      }

      const normalizedUser = normalizeAuthUser(
        data.user,
        'googleuser@example.com',
        1500,
        true,
        'Google User'
      );
      setAuthenticatedSession(data.accessToken);
      setUser(normalizedUser);
      localStorage.setItem(USER_CACHE_KEY, JSON.stringify(normalizedUser));
      console.log('User after Google login:', data.user);
      navigate('/');
    } catch (error) {
      handleError(error);
      throw error;
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthContext.Provider
      value={{
        token,
        isAuthenticated: !!token,
        loading,
        error,
        handleError,
        clearError,
        login,
        logout,
        signup,
        verifyEmail,
        resendVerification,
        forgotPassword,
        confirmForgotPassword,
        googleLogin,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
};
