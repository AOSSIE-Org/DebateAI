import { useContext, useState } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { Provider, useAtomValue } from 'jotai';
import { AuthContext, AuthProvider } from '../authContext';
import { userAtom } from '@/state/userAtom';
import { mockFetch } from '@/test/mockFetch';

function TestConsumer() {
  const auth = useContext(AuthContext);
  const user = useAtomValue(userAtom);
  const [rejectedCode, setRejectedCode] = useState('none');
  if (!auth) throw new Error('Missing AuthContext');

  return (
    <div>
      <span data-testid="authenticated">{String(auth.isAuthenticated)}</span>
      <span data-testid="token">{auth.token ?? 'none'}</span>
      <span data-testid="user-email">{user?.email ?? 'none'}</span>
      <span data-testid="error">{auth.error ?? 'none'}</span>
      <span data-testid="error-code">{rejectedCode}</span>
      <button
        type="button"
        onClick={() =>
          auth.login('alice@example.com', 'Password123!').catch((err: Error & { code?: string }) => {
            setRejectedCode(err?.code ?? 'none');
          })
        }
      >
        Login
      </button>
      <button type="button" onClick={() => auth.logout()}>
        Logout
      </button>
      <button
        type="button"
        onClick={() => auth.verifyEmail('alice@example.com', '123456').catch(() => {})}
      >
        Verify Email
      </button>
    </div>
  );
}

function renderWithAuth(initialRoute = '/auth') {
  return render(
    <Provider>
      <MemoryRouter initialEntries={[initialRoute]}>
        <AuthProvider>
          <Routes>
            <Route path="/" element={<><p>home page</p><TestConsumer /></>} />
            <Route path="/auth" element={<><p>auth page</p><TestConsumer /></>} />
          </Routes>
        </AuthProvider>
      </MemoryRouter>
    </Provider>
  );
}

describe('AuthContext', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('logs in, stores token and user profile without password, and navigates home', async () => {
    mockFetch([
      {
        match: '/login',
        method: 'POST',
        status: 200,
        body: {
          accessToken: 'jwt-token-123',
          user: { id: 'u1', email: 'alice@example.com', displayName: 'Alice' },
        },
      },
      { match: '/verifyToken', method: 'POST', status: 200, body: { valid: true } },
      {
        match: '/user/fetchprofile',
        method: 'GET',
        status: 200,
        body: { profile: { id: 'u1', email: 'alice@example.com', displayName: 'Alice' } },
      },
    ]);

    renderWithAuth('/auth');
    await userEvent.click(screen.getByRole('button', { name: 'Login' }));

    await waitFor(() => {
      expect(screen.getByText('home page')).toBeInTheDocument();
    });
    expect(screen.getByTestId('authenticated')).toHaveTextContent('true');
    expect(screen.getByTestId('token')).toHaveTextContent('jwt-token-123');
    expect(screen.getByTestId('user-email')).toHaveTextContent('alice@example.com');
    expect(localStorage.getItem('token')).toBe('jwt-token-123');

    const cached = JSON.parse(localStorage.getItem('userProfile') || '{}');
    expect(cached.email).toBe('alice@example.com');
    expect(cached.password).toBe('');
  });

  it('ignores missing accessToken in login response so "undefined" is never persisted', async () => {
    mockFetch([
      {
        match: '/login',
        method: 'POST',
        status: 200,
        body: { user: { id: 'u1', email: 'alice@example.com' } },
      },
    ]);

    renderWithAuth('/auth');
    await userEvent.click(screen.getByRole('button', { name: 'Login' }));

    await waitFor(() => {
      expect(screen.getByText('home page')).toBeInTheDocument();
    });
    expect(localStorage.getItem('token')).toBeNull();
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
  });

  it('surfaces login error message and EMAIL_NOT_VERIFIED state on 401', async () => {
    mockFetch([
      {
        match: '/login',
        method: 'POST',
        status: 401,
        body: { error: 'Please verify your email first', code: 'EMAIL_NOT_VERIFIED' },
      },
    ]);

    renderWithAuth('/auth');
    await userEvent.click(screen.getByRole('button', { name: 'Login' }));

    await waitFor(() => {
      expect(screen.getByTestId('error')).toHaveTextContent('Please verify your email first');
      expect(screen.getByTestId('error-code')).toHaveTextContent('EMAIL_NOT_VERIFIED');
    });
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
  });

  it('clears token and redirects to /auth when startup verifyToken returns 401', async () => {
    localStorage.setItem('token', 'stale-token');
    mockFetch([
      { match: '/verifyToken', method: 'POST', status: 401, body: { error: 'Invalid token' } },
    ]);

    renderWithAuth('/');

    await waitFor(() => {
      expect(screen.getByText('auth page')).toBeInTheDocument();
    });
    expect(localStorage.getItem('token')).toBeNull();
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
  });

  it('keeps session on transient 500 during verifyToken and loads profile on 200', async () => {
    localStorage.setItem('token', 'valid-token');
    mockFetch([
      { match: '/verifyToken', method: 'POST', status: 500, body: { error: 'Server busy' } },
    ]);

    const { unmount } = renderWithAuth('/');
    await waitFor(() => {
      expect(screen.getByTestId('token')).toHaveTextContent('valid-token');
    });
    expect(localStorage.getItem('token')).toBe('valid-token');
    unmount();

    mockFetch([
      { match: '/verifyToken', method: 'POST', status: 200, body: { valid: true } },
      {
        match: '/user/fetchprofile',
        method: 'GET',
        status: 200,
        body: { profile: { _id: 'u2', email: 'bob@example.com', displayName: 'Bob' } },
      },
    ]);

    renderWithAuth('/');
    await waitFor(() => {
      expect(screen.getByTestId('user-email')).toHaveTextContent('bob@example.com');
    });
    expect(JSON.parse(localStorage.getItem('userProfile') || '{}').displayName).toBe('Bob');
  });

  it('clears token and cached profile on logout and navigates to /auth', async () => {
    localStorage.setItem('token', 'active-token');
    localStorage.setItem('userProfile', JSON.stringify({ email: 'alice@example.com' }));
    mockFetch([
      { match: '/verifyToken', method: 'POST', status: 200, body: { valid: true } },
      {
        match: '/user/fetchprofile',
        method: 'GET',
        status: 200,
        body: { profile: { id: 'u1', email: 'alice@example.com' } },
      },
    ]);

    renderWithAuth('/');
    await waitFor(() => {
      expect(screen.getByTestId('user-email')).toHaveTextContent('alice@example.com');
    });

    await userEvent.click(screen.getByRole('button', { name: 'Logout' }));

    await waitFor(() => {
      expect(screen.getByText('auth page')).toBeInTheDocument();
    });
    expect(localStorage.getItem('token')).toBeNull();
    expect(localStorage.getItem('userProfile')).toBeNull();
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
    expect(screen.getByTestId('user-email')).toHaveTextContent('none');
  });

  it('rejects auth requests before calling fetch when stored custom server URL is invalid', async () => {
    localStorage.setItem('debateai:server', 'ftp://invalid.example.com');
    const fetchSpy = mockFetch([]);

    renderWithAuth('/auth');
    await userEvent.click(screen.getByRole('button', { name: 'Login' }));

    await waitFor(() => {
      expect(screen.getByTestId('error')).toHaveTextContent(
        'The custom server URL is invalid. Fix it, or switch to the official server.'
      );
    });
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it('verifies email, stores verified session without password, and navigates home', async () => {
    mockFetch([
      {
        match: '/verifyEmail',
        method: 'POST',
        status: 200,
        body: {
          accessToken: 'verified-jwt-456',
          user: { id: 'u9', email: 'alice@example.com', displayName: 'Alice', isVerified: true },
        },
      },
      { match: '/verifyToken', method: 'POST', status: 200, body: { valid: true } },
      {
        match: '/user/fetchprofile',
        method: 'GET',
        status: 200,
        body: {
          profile: { id: 'u9', email: 'alice@example.com', displayName: 'Alice', isVerified: true },
        },
      },
    ]);

    renderWithAuth('/auth');
    await userEvent.click(screen.getByRole('button', { name: 'Verify Email' }));

    await waitFor(() => {
      expect(screen.getByText('home page')).toBeInTheDocument();
    });
    expect(screen.getByTestId('authenticated')).toHaveTextContent('true');
    expect(screen.getByTestId('token')).toHaveTextContent('verified-jwt-456');
    expect(localStorage.getItem('token')).toBe('verified-jwt-456');

    const cached = JSON.parse(localStorage.getItem('userProfile') || '{}');
    expect(cached.email).toBe('alice@example.com');
    expect(cached.isVerified).toBe(true);
    expect(cached.password).toBe('');
  });

  it('surfaces error and stays unauthenticated when verifyEmail fails', async () => {
    mockFetch([
      {
        match: '/verifyEmail',
        method: 'POST',
        status: 400,
        body: { error: 'Invalid verification code' },
      },
    ]);

    renderWithAuth('/auth');
    await userEvent.click(screen.getByRole('button', { name: 'Verify Email' }));

    await waitFor(() => {
      expect(screen.getByTestId('error')).toHaveTextContent('Invalid verification code');
    });
    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
    expect(localStorage.getItem('token')).toBeNull();
  });

  it('ignores a stale 401 verifyToken response that resolves after a newer login', async () => {
    localStorage.setItem('token', 'old-token');

    let resolveStaleVerify!: (res: Response) => void;
    let staleVerifyRequested!: () => void;
    const staleVerifyRequestedPromise = new Promise<void>((resolve) => {
      staleVerifyRequested = resolve;
    });
    const staleVerifyPromise = new Promise<Response>((resolve) => {
      resolveStaleVerify = resolve;
    });

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        const authHeader = (init?.headers as Record<string, string> | undefined)?.Authorization;

        if (url.includes('/verifyToken') && authHeader === 'Bearer old-token') {
          staleVerifyRequested();
          return staleVerifyPromise;
        }
        if (url.includes('/login')) {
          return {
            ok: true,
            status: 200,
            json: async () => ({
              accessToken: 'fresh-token',
              user: { id: 'u2', email: 'alice@example.com', displayName: 'Alice' },
            }),
          } as Response;
        }
        if (url.includes('/verifyToken') && authHeader === 'Bearer fresh-token') {
          return { ok: true, status: 200, json: async () => ({ valid: true }) } as Response;
        }
        if (url.includes('/user/fetchprofile')) {
          return {
            ok: true,
            status: 200,
            json: async () => ({ profile: { id: 'u2', email: 'alice@example.com', displayName: 'Alice' } }),
          } as Response;
        }
        return { ok: false, status: 404, json: async () => ({}) } as Response;
      })
    );

    renderWithAuth('/auth');
    await staleVerifyRequestedPromise;

    await userEvent.click(screen.getByRole('button', { name: 'Login' }));

    await waitFor(() => {
      expect(screen.getByText('home page')).toBeInTheDocument();
    });
    expect(screen.getByTestId('token')).toHaveTextContent('fresh-token');

    // Now resolve the older in-flight verifyToken request with 401 inside act and flush pending tasks;
    // the race guard must prevent it from clearing the newer session.
    await act(async () => {
      resolveStaleVerify({
        ok: false,
        status: 401,
        json: async () => ({ error: 'Expired' }),
      } as Response);
      await staleVerifyPromise;
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(screen.getByText('home page')).toBeInTheDocument();
    expect(screen.getByTestId('authenticated')).toHaveTextContent('true');
    expect(screen.getByTestId('token')).toHaveTextContent('fresh-token');
    expect(localStorage.getItem('token')).toBe('fresh-token');
  });

  it('ignores a stale verifyToken profile fetch that resolves after logout', async () => {
    localStorage.setItem('token', 'old-token');

    let resolveStaleProfile!: (res: Response) => void;
    let profileRequested!: () => void;
    const profileRequestedPromise = new Promise<void>((resolve) => {
      profileRequested = resolve;
    });
    const staleProfilePromise = new Promise<Response>((resolve) => {
      resolveStaleProfile = resolve;
    });

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes('/verifyToken')) {
          return { ok: true, status: 200, json: async () => ({ valid: true }) } as Response;
        }
        if (url.includes('/user/fetchprofile')) {
          profileRequested();
          return staleProfilePromise;
        }
        return { ok: false, status: 404, json: async () => ({}) } as Response;
      })
    );

    renderWithAuth('/');
    await profileRequestedPromise;

    await userEvent.click(screen.getByRole('button', { name: 'Logout' }));
    await waitFor(() => {
      expect(screen.getByText('auth page')).toBeInTheDocument();
    });

    // Resolve the earlier /user/fetchprofile call inside act and flush pending tasks (including response.json());
    // user state must stay cleared.
    await act(async () => {
      resolveStaleProfile({
        ok: true,
        status: 200,
        json: async () => ({ profile: { id: 'u1', email: 'stale@example.com' } }),
      } as Response);
      await staleProfilePromise;
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(screen.getByTestId('authenticated')).toHaveTextContent('false');
    expect(screen.getByTestId('user-email')).toHaveTextContent('none');
    expect(localStorage.getItem('userProfile')).toBeNull();
  });
});
