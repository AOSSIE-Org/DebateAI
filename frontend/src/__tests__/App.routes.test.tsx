import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Outlet } from 'react-router-dom';
import { Provider } from 'jotai';
import App from '../App';
import { mockFetch } from '@/test/mockFetch';

vi.mock('../components/Layout', () => ({
  default: () => (
    <div data-testid="layout-shell">
      <Outlet />
    </div>
  ),
}));
vi.mock('../Pages/Home', () => ({ default: () => <p>Home Page</p> }));
vi.mock('../Pages/Authentication', () => ({ default: () => <p>Auth Page</p> }));
vi.mock('../Pages/StartDebate', () => ({ default: () => <p>Start Debate Page</p> }));
vi.mock('../Pages/Profile', () => ({ default: () => <p>Profile Page</p> }));
vi.mock('../Pages/Leaderboard', () => ({ default: () => <p>Leaderboard Page</p> }));
vi.mock('../Pages/About', () => ({ default: () => <p>About Page</p> }));
vi.mock('../Pages/NotFound', () => ({ default: () => <p>Not Found Page</p> }));
vi.mock('../Pages/OnlineDebateRoom', () => ({ default: () => <p>Online Debate Room</p> }));
vi.mock('../Pages/DebateRoom', () => ({ default: () => <p>Bot Debate Room</p> }));
vi.mock('../Pages/TeamDebateRoom', () => ({ default: () => <p>Team Debate Room</p> }));
vi.mock('../Pages/Game', () => ({ default: () => <p>Game Page</p> }));
vi.mock('../Pages/BotSelection', () => ({ default: () => <p>Bot Selection</p> }));
vi.mock('../Pages/StrengthenArgument', () => ({ default: () => <p>Strengthen Argument</p> }));
vi.mock('../Pages/SpeechTest', () => ({ default: () => <p>Speech Test</p> }));
vi.mock('../Pages/PrivacyPolicy', () => ({ default: () => <p>Privacy Policy</p> }));
vi.mock('../Pages/TermsOfService', () => ({ default: () => <p>Terms Of Service</p> }));
vi.mock('../Pages/CoachPage', () => ({ default: () => <p>Coach Page</p> }));
vi.mock('../components/ChatRoom', () => ({ default: () => <p>Spectator Chat</p> }));
vi.mock('../Pages/TournamentHub', () => ({ default: () => <p>Tournament Hub</p> }));
vi.mock('../Pages/TournamentDetails', () => ({ default: () => <p>Tournament Details</p> }));
vi.mock('../Pages/TournamentBracketPage', () => ({ default: () => <p>Tournament Bracket</p> }));
vi.mock('../Pages/CreateTournament', () => ({ default: () => <p>Create Tournament</p> }));
vi.mock('../Pages/ProsConsChallenge', () => ({ default: () => <p>Pros Cons</p> }));
vi.mock('../Pages/TeamBuilder', () => ({ default: () => <p>Team Builder</p> }));
vi.mock('../Pages/CommunityFeed', () => ({ default: () => <p>Community Feed</p> }));
vi.mock('../Pages/Admin/AdminSignup', () => ({ default: () => <p>Admin Login</p> }));
vi.mock('../Pages/Admin/AdminDashboard', () => ({ default: () => <p>Admin Dashboard</p> }));
vi.mock('../Pages/ViewDebate', () => ({ default: () => <p>View Debate</p> }));
vi.mock('../Pages/SupportOpenSource', () => ({ default: () => <p>Support Open Source</p> }));

function renderAppAt(route: string) {
  return render(
    <Provider>
      <MemoryRouter initialEntries={[route]}>
        <App />
      </MemoryRouter>
    </Provider>
  );
}

describe('App routing & ProtectedRoute guards', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('redirects unauthenticated users from protected routes back to Home', () => {
    const { unmount } = renderAppAt('/startDebate');
    expect(screen.getByText('Home Page')).toBeInTheDocument();
    unmount();

    renderAppAt('/profile');
    expect(screen.getByText('Home Page')).toBeInTheDocument();
  });

  it('allows unauthenticated users onto public routes', () => {
    renderAppAt('/about');
    expect(screen.getByText('About Page')).toBeInTheDocument();
  });

  it('redirects authenticated users away from / and /auth to /startDebate', async () => {
    localStorage.setItem('token', 'valid-token');
    mockFetch([
      { match: '/verifyToken', method: 'POST', status: 200, body: { valid: true } },
      { match: '/user/fetchprofile', method: 'GET', status: 200, body: { profile: { id: 'u1', email: 'a@b.com' } } },
    ]);

    const { unmount } = renderAppAt('/');
    await waitFor(() => {
      expect(screen.getByText('Start Debate Page')).toBeInTheDocument();
    });
    unmount();

    renderAppAt('/auth');
    await waitFor(() => {
      expect(screen.getByText('Start Debate Page')).toBeInTheDocument();
    });
  });

  it('renders protected pages and normalizes /start-debate alias when authenticated', async () => {
    localStorage.setItem('token', 'valid-token');
    mockFetch([
      { match: '/verifyToken', method: 'POST', status: 200, body: { valid: true } },
      { match: '/user/fetchprofile', method: 'GET', status: 200, body: { profile: { id: 'u1', email: 'a@b.com' } } },
    ]);

    const { unmount } = renderAppAt('/start-debate');
    await waitFor(() => {
      expect(screen.getByText('Start Debate Page')).toBeInTheDocument();
    });
    unmount();

    renderAppAt('/debate-room/room-42');
    await waitFor(() => {
      expect(screen.getByText('Online Debate Room')).toBeInTheDocument();
    });
  });

  it('renders NotFound for unknown routes', () => {
    renderAppAt('/does-not-exist');
    expect(screen.getByText('Not Found Page')).toBeInTheDocument();
  });
});
