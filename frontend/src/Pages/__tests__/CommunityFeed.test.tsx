import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import CommunityFeed from '../CommunityFeed';
import { mockFetch } from '../../test/mockFetch';

const ME = '665f1c2a9b1e8a0012345601';
const AISHA = '665f1c2a9b1e8a0012345611';
const RAHUL = '665f1c2a9b1e8a0012345612';

vi.mock('../../hooks/useUser', () => ({
  useUser: () => ({ user: { id: ME, displayName: 'Me' } }),
}));
vi.mock('../../components/CommentTree', () => ({ default: () => <div>comments</div> }));
vi.mock('../../components/ProfileHover', () => ({
  default: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

const post = (n: number, userId: string, displayName: string, isOwnPost = false) => ({
  id: `post-${n}`,
  transcriptId: `transcript-${n}`,
  userId,
  email: `${displayName.toLowerCase()}@example.com`,
  displayName,
  topic: `Topic ${n}`,
  debateType: 'user_vs_bot',
  opponent: 'Rookie Rick',
  result: 'win',
  commentCount: 0,
  createdAt: '2026-12-07T12:00:00Z',
  isOwnPost,
});

const followingCalls = (fetchMock: ReturnType<typeof mockFetch>) =>
  fetchMock.mock.calls.filter(([url]) => String(url).includes(`/users/${ME}/following`));

describe('CommunityFeed follow status', () => {
  beforeEach(() => localStorage.setItem('token', 'test-token'));
  afterEach(() => vi.unstubAllGlobals());

  it('fetches the following list once for the whole feed', async () => {
    const fetchMock = mockFetch([
      {
        match: '/posts/feed',
        body: {
          posts: [
            post(1, AISHA, 'Aisha'),
            post(2, RAHUL, 'Rahul'),
            post(3, AISHA, 'Aisha'),
            post(4, RAHUL, 'Rahul'),
            post(5, ME, 'Me', true),
          ],
          total: 5,
          page: 1,
          limit: 20,
        },
      },
      { match: `/users/${ME}/following`, body: { following: [{ id: AISHA }] } },
    ]);

    render(<CommunityFeed />);
    expect(await screen.findByText('Topic 1')).toBeInTheDocument();

    expect(followingCalls(fetchMock)).toHaveLength(1);
    // Aisha is followed (2 posts), Rahul is not (2 posts), own post shows Delete.
    expect(screen.getAllByRole('button', { name: /Following/ })).toHaveLength(2);
    expect(screen.getAllByRole('button', { name: /^Follow$/ })).toHaveLength(2);
    expect(screen.getByRole('button', { name: /Delete/ })).toBeInTheDocument();
  });

  it('shows Follow buttons when the following request fails', async () => {
    const fetchMock = mockFetch([
      {
        match: '/posts/feed',
        body: { posts: [post(1, AISHA, 'Aisha'), post(2, RAHUL, 'Rahul')], total: 2, page: 1, limit: 20 },
      },
      { match: `/users/${ME}/following`, status: 500, body: { error: 'boom' } },
    ]);

    render(<CommunityFeed />);
    expect(await screen.findByText('Topic 1')).toBeInTheDocument();

    expect(followingCalls(fetchMock)).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: /^Follow$/ })).toHaveLength(2);
    expect(screen.queryByRole('button', { name: /Following/ })).toBeNull();
  });

  it('does not request the following list when every post is the user\'s own', async () => {
    const fetchMock = mockFetch([
      {
        match: '/posts/feed',
        body: { posts: [post(1, ME, 'Me', true)], total: 1, page: 1, limit: 20 },
      },
    ]);

    render(<CommunityFeed />);
    expect(await screen.findByText('Topic 1')).toBeInTheDocument();
    expect(followingCalls(fetchMock)).toHaveLength(0);
  });
});
