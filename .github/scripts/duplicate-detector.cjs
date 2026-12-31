// Suggests possible duplicate issues. It never closes anything.
const MARKER = '<!-- duplicate-detector -->';
const LABEL = 'duplicate';
const MAX_MATCHES = 3;
const MODEL = 'models/gemini-embedding-2';
// Each scoring method has its own scale: suggest = comment, label = comment + label.
const THRESHOLDS = {
  lexical: { suggest: 0.4, label: 0.75 },
  semantic: { suggest: 0.85, label: 0.92 },
};

const STOP_WORDS = new Set(
  ('a an and are as at be been but by can do does for from has have if in into is it its ' +
    'no not of on or should so than that the then there these this to was when where which ' +
    'will with would i we you bug feature issue problem expected actual behavior behaviour ' +
    'steps reproduce description screenshots add please assign').split(' ')
);

function clean(text) {
  return (text || '')
    .replace(/<!--[\s\S]*?-->/g, ' ') // template comments
    .replace(/```[\s\S]*?```/g, ' ') // logs and code
    .replace(/!?\[[^\]]*\]\([^)]*\)/g, ' ') // links and images
    .replace(/https?:\/\/\S+/g, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/^\s*#{1,6} .*$/gm, ' '); // template headings
}

function tokenize(text) {
  return (text.toLowerCase().match(/[a-z0-9]+/g) || [])
    .filter((w) => w.length > 1 && !STOP_WORDS.has(w))
    .map((w) => (w.length > 3 ? w.replace(/s$/, '') : w));
}

// The title says the most, so it counts three times.
function issueTokens(issue) {
  const title = tokenize(clean(issue.title));
  return [...title, ...title, ...title, ...tokenize(clean(issue.body))];
}

function cosine(a, b) {
  let dot = 0;
  let na = 0;
  let nb = 0;
  for (const [k, v] of a) {
    na += v * v;
    dot += v * (b.get(k) || 0);
  }
  for (const v of b.values()) nb += v * v;
  return na && nb ? dot / Math.sqrt(na * nb) : 0;
}

// TF-IDF: rare words weigh more than words found in every issue.
function lexicalRank(target, others) {
  const docs = [target, ...others].map(issueTokens);
  const df = new Map();
  for (const doc of docs) {
    for (const w of new Set(doc)) df.set(w, (df.get(w) || 0) + 1);
  }
  const vectors = docs.map((doc) => {
    const v = new Map();
    for (const w of doc) v.set(w, (v.get(w) || 0) + 1);
    for (const [w, tf] of v) {
      v.set(w, (1 + Math.log(tf)) * (Math.log((1 + docs.length) / (1 + df.get(w))) + 1));
    }
    return v;
  });
  return others
    .map((issue, i) => ({ number: issue.number, score: cosine(vectors[0], vectors[i + 1]) }))
    .sort((a, b) => b.score - a.score);
}

async function embed(issues, apiKey) {
  const res = await fetch(
    `https://generativelanguage.googleapis.com/v1beta/${MODEL}:batchEmbedContents`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'x-goog-api-key': apiKey },
      body: JSON.stringify({
        requests: issues.map((i) => ({
          model: MODEL,
          content: { parts: [{ text: `${i.title}\n${clean(i.body)}`.slice(0, 2000) }] },
          outputDimensionality: 768,
        })),
      }),
      signal: AbortSignal.timeout(30000),
    }
  );
  if (!res.ok) throw new Error(`Gemini API returned ${res.status}`);
  const data = await res.json();
  return data.embeddings.map((e) => new Map(e.values.map((v, i) => [i, v])));
}

async function rank(target, others, apiKey, log = console.log) {
  const lexical = lexicalRank(target, others);
  if (!apiKey || others.length === 0) return { method: 'lexical', ranked: lexical };
  try {
    // Re-rank the closest 99 by meaning (one request holds 100 texts).
    const byNumber = new Map(others.map((i) => [i.number, i]));
    const candidates = lexical.slice(0, 99).map((m) => byNumber.get(m.number));
    const [first, ...rest] = await embed([target, ...candidates], apiKey);
    const ranked = candidates
      .map((issue, i) => ({ number: issue.number, score: cosine(first, rest[i]) }))
      .sort((a, b) => b.score - a.score);
    return { method: 'semantic', ranked };
  } catch (error) {
    log(`Semantic matching failed, using text matching: ${error.message}`);
    return { method: 'lexical', ranked: lexical };
  }
}

function pickMatches({ method, ranked }) {
  const limits = THRESHOLDS[method];
  const matches = ranked.filter((m) => m.score >= limits.suggest).slice(0, MAX_MATCHES);
  return { matches, shouldLabel: matches.length > 0 && matches[0].score >= limits.label };
}

// Only issue numbers go in the comment, so no user text is echoed back.
function buildComment(matches) {
  return [
    MARKER,
    '### Possible duplicate issues',
    '',
    ...matches.map((m) => `- #${m.number} (similarity ${Math.round(m.score * 100)}%)`),
    '',
    'This is an automated suggestion and may be wrong. If one of these covers your report, ' +
      'please add your details there and close this issue. Otherwise, say how yours differs.',
  ].join('\n');
}

async function run({ github, context, core, apiKey }) {
  const { owner, repo } = context.repo;
  const number = Number(context.payload.issue?.number ?? context.payload.inputs?.issue_number);
  const issue_number = number;
  const { data: target } = await github.rest.issues.get({ owner, repo, issue_number });
  if (target.pull_request || target.user.type === 'Bot') return;

  const comments = await github.paginate(github.rest.issues.listComments, {
    owner, repo, issue_number, per_page: 100,
  });
  if (comments.some((c) => c.user.type === 'Bot' && c.body.includes(MARKER))) return;

  const all = await github.paginate(github.rest.issues.listForRepo, {
    owner, repo, state: 'all', per_page: 100,
  });
  const others = all.filter((i) => !i.pull_request && i.number < number);
  const result = await rank(target, others, apiKey, core.warning);
  core.info(`${result.method}: ${JSON.stringify(result.ranked.slice(0, 5))}`);

  const { matches, shouldLabel } = pickMatches(result);
  if (matches.length === 0) return;
  await github.rest.issues.createComment({
    owner, repo, issue_number, body: buildComment(matches),
  });
  if (shouldLabel) {
    await github.rest.issues.addLabels({ owner, repo, issue_number, labels: [LABEL] });
  }
}

module.exports = { run, rank, lexicalRank, pickMatches, buildComment, tokenize, MARKER };
