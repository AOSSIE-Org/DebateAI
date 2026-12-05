import { useContext } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { Provider, useAtomValue } from 'jotai';
import { AuthContext, AuthProvider } from '../authContext';
import { userAtom } from '@/state/userAtom';
import { mockFetch } from '@/test/mockFetch';

function TestConsumer() {
  const auth = useContext(AuthContext);
  const user = useAtomValue(userAtom);
  if (!auth) throw new Error('Missing AuthContext');

  return (
    <div>
      <span data-testid="authenticated">{String(auth.isAuthenticated)}</span>
      <span data-testid="token">{auth.token ?? 'none'}</span>
      <span data-testid="user-email">{user?.email ?? 'none'}</span>
      <span data-testid="error">{auth.error ?? 'none'}</span>
      <button
        type="button"
        onClick={() => auth.login('alice@example.com', 'Password123!').catch(() => {})}
      >
        Login
      </button>
      <button type="button" onClick={() => auth.logout()}>
        Logout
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
});
