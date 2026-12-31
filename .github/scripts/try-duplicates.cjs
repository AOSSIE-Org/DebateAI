// Local dry run: prints scores for one issue and changes nothing.
// Usage: node .github/scripts/try-duplicates.cjs <issue-number> [owner/repo]
const { rank, pickMatches } = require('./duplicate-detector.cjs');

async function main() {
  const [number, repo = 'AOSSIE-Org/DebateAI'] = process.argv.slice(2);
  const headers = process.env.GITHUB_TOKEN
    ? { Authorization: `Bearer ${process.env.GITHUB_TOKEN}` }
    : {};
  const all = [];
  for (let page = 1; ; page++) {
    const url = `https://api.github.com/repos/${repo}/issues?state=all&per_page=100&page=${page}`;
    const res = await fetch(url, { headers });
    if (!res.ok) throw new Error(`GitHub API returned ${res.status}`);
    const batch = await res.json();
    all.push(...batch.filter((i) => !i.pull_request));
    if (batch.length < 100) break;
  }
  const target = all.find((i) => i.number === Number(number));
  if (!target) throw new Error(`Issue #${number} not found`);
  const others = all.filter((i) => i.number < target.number);
  const result = await rank(target, others, process.env.GEMINI_API_KEY);
  console.log(result.method, result.ranked.slice(0, 5));
  console.log(pickMatches(result));
}

main().catch((error) => {
  console.error(error.message);
  process.exit(1);
});
