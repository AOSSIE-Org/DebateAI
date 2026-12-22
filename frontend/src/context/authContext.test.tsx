import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { useContext } from 'react';
import { Provider } from 'jotai';
import { MemoryRouter } from 'react-router-dom';
import { AuthContext, AuthProvider } from './authContext';

function response(body: unknown): Response {
  return {
    ok: true,
    status: 200,
    text: async () => JSON.stringify(body),
  } as Response;
}

function AuthStatus() {
  const auth = useContext(AuthContext);
  return <div>{auth?.isAuthenticated ? 'Signed in' : 'Signed out'}</div>;
}

describe('AuthProvider response validation', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('clears a saved session when the profile response is malformed', async () => {
    localStorage.setItem('token', 'saved-token');
    localStorage.setItem('userProfile', '{"id":"cached"}');
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(response({}))
        .mockResolvedValueOnce(response({ profile: null }))
    );

    render(
      <Provider>
        <MemoryRouter>
          <AuthProvider>
            <AuthStatus />
          </AuthProvider>
        </MemoryRouter>
      </Provider>
    );

    expect(await screen.findByText('Signed out')).toBeInTheDocument();
    await waitFor(() => {
      expect(localStorage.getItem('token')).toBeNull();
      expect(localStorage.getItem('userProfile')).toBeNull();
    });
  });
});
