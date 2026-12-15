
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import CommunityFeed from "./CommunityFeed";

vi.mock("../config/config", () => ({
  default: { baseUrl: "http://localhost:1313" },
}));

vi.mock("../hooks/useUser", () => ({
  useUser: () => ({ user: { id: "current-user" } }),
}));

vi.mock("../components/ProfileHover", () => ({
  default: ({ children }: { children: ReactNode }) => children,
}));

vi.mock("../components/CommentTree", () => ({
  default: () => null,
}));

const createPost = (
  id: string,
  userId: string,
  isOwnPost = false
) => ({
  id,
  transcriptId: `transcript-${id}`,
  userId,
  displayName: userId,
  topic: `Debate ${id}`,
  debateType: "AI",
  opponent: "Bot",
  result: "win",
  commentCount: 0,
  createdAt: "2026-01-01T00:00:00Z",
  isOwnPost,
});

const jsonResponse = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), { status });

const followingURL =
  "http://localhost:1313/users/current-user/following";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("CommunityFeed follow status", () => {
  it("fetches the following list only once for multiple posts", async () => {
    localStorage.setItem("token", "test-token");

    const posts = [
      createPost("1", "user-a"),
      createPost("2", "user-b"),
      createPost("3", "user-a"),
      createPost("4", "current-user", true),
    ];

    const fetchMock = vi.fn(async (url: string) => {
      if (url.endsWith("/posts/feed")) {
        return jsonResponse({ posts });
      }

      if (url === followingURL) {
        return jsonResponse({
          following: [{ id: "user-a" }],
        });
      }

      throw new Error(`Unexpected request: ${url}`);
    });

    vi.stubGlobal("fetch", fetchMock);

    render(<CommunityFeed />);

    await screen.findByText("Debate 1");

    const followingCalls = fetchMock.mock.calls.filter(
      ([url]) => url === followingURL
    );

    expect(followingCalls).toHaveLength(1);

    const buttons = screen.getAllByRole("button", {
      name: /^(Follow|Following|Delete)$/,
    });

    expect(buttons.map((button) => button.textContent)).toEqual([
      "Following",
      "Follow",
      "Following",
      "Delete",
    ]);
  });

  it("skips the following request when all posts belong to the current user", async () => {
    localStorage.setItem("token", "test-token");

    const fetchMock = vi.fn(async (url: string) => {
      if (url.endsWith("/posts/feed")) {
        return jsonResponse({
          posts: [createPost("1", "current-user", true)],
        });
      }

      throw new Error(`Unexpected request: ${url}`);
    });

    vi.stubGlobal("fetch", fetchMock);

    render(<CommunityFeed />);

    await screen.findByText("Debate 1");

    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("still displays posts when the following request fails", async () => {
    localStorage.setItem("token", "test-token");

    const fetchMock = vi.fn(async (url: string) => {
      if (url.endsWith("/posts/feed")) {
        return jsonResponse({
          posts: [createPost("1", "user-a")],
        });
      }

      if (url === followingURL) {
        return jsonResponse({ error: "Server error" }, 500);
      }

      throw new Error(`Unexpected request: ${url}`);
    });

    vi.stubGlobal("fetch", fetchMock);

    render(<CommunityFeed />);

    await screen.findByText("Debate 1");

    expect(
      screen.getByRole("button", { name: "Follow" })
    ).toBeInTheDocument();

    expect(
      screen.queryByText("Failed to load feed")
    ).not.toBeInTheDocument();
  });
});
