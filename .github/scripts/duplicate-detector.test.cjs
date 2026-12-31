const test = require('node:test');
const assert = require('node:assert');
const d = require('./duplicate-detector.cjs');

const issues = [
  { number: 1, title: '[BUG]: Duplicate routes in App.tsx', body: 'Routes are declared twice.' },
  { number: 2, title: 'Password reset email never arrives', body: 'No mail after reset.' },
  { number: 3, title: 'Add dark mode to leaderboard', body: 'The page is too bright.' },
];

test('ranks the matching issue first', () => {
  const target = { number: 4, title: 'App.tsx has duplicate routes', body: 'Same route twice.' };
  const [best] = d.lexicalRank(target, issues);
  assert.strictEqual(best.number, 1);
  assert.ok(best.score >= 0.4);
});

test('suggests nothing for an unrelated issue', () => {
  const target = { number: 4, title: 'WebSocket disconnects on mobile', body: null };
  const { matches } = d.pickMatches({ method: 'lexical', ranked: d.lexicalRank(target, issues) });
  assert.deepStrictEqual(matches, []);
});

test('labels only above the higher threshold', () => {
  const at = (score) => d.pickMatches({ method: 'lexical', ranked: [{ number: 1, score }] });
  assert.strictEqual(at(0.5).shouldLabel, false);
  assert.strictEqual(at(0.8).shouldLabel, true);
});

test('falls back to text matching when the API fails', async (t) => {
  t.mock.method(global, 'fetch', async () => ({ ok: false, status: 429 }));
  const result = await d.rank(issues[0], issues.slice(1), 'key', () => {});
  assert.strictEqual(result.method, 'lexical');
});

test('handles a repository with no older issues', async () => {
  const result = await d.rank(issues[0], [], 'key');
  assert.deepStrictEqual(d.pickMatches(result).matches, []);
});
