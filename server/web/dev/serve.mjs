// Dev-only stand-in for the Go server: serves web/ and answers /api/* from
// fixtures.json (mutations live in memory). Not embedded in the binary.
//   node server/web/dev/serve.mjs            → http://localhost:8081
//   PORT=9000 EMPTY=1 DELAY=600 node …       → empty library, slow API
//   NOKEY=1 node …                           → no TMDB key saved yet
// A test key of "good" passes; anything else is rejected.
import { createServer } from 'node:http';
import { readFileSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..');
const fx = JSON.parse(readFileSync(join(here, 'fixtures.json'), 'utf8'));
if (process.env.EMPTY) Object.assign(fx, { movies: [], details: {}, unmatched: [], insights: {}, status: { ...fx.status, movieCount: 0, fileCount: 0, unmatchedCount: 0, lastScanAt: null, imdbUpdatedAt: null, probe: { done: 0, total: 0 } } });
if (process.env.NOKEY) {
  Object.assign(fx.settings, { tmdbKeySet: false, tmdbKeyHint: null });
  fx.status.tmdbConfigured = false;
}
const DURATION = /^(\d+)(m|h)$/;
const minutes = v => { const m = DURATION.exec(v ?? ''); return m ? Number(m[1]) * (m[2] === 'h' ? 60 : 1) : NaN; };
let tmdbKey = fx.settings.tmdbKeySet ? 'storedkey-ab08' : '';

function putSettings(b) {
  if (!b || typeof b !== 'object') return [400, { error: 'invalid JSON body' }];
  if (b.scanInterval !== undefined && !(minutes(b.scanInterval) >= 1)) return [400, { error: `scanInterval: want a duration ≥ 1m, got "${b.scanInterval}"` }];
  if (b.imdbRefresh !== undefined && !(minutes(b.imdbRefresh) >= 60)) return [400, { error: `imdbRefresh: want a duration ≥ 1h, got "${b.imdbRefresh}"` }];
  if (b.probeConcurrency !== undefined && !(Number.isInteger(b.probeConcurrency) && b.probeConcurrency >= 1 && b.probeConcurrency <= 8)) return [400, { error: `probeConcurrency: want 1–8, got ${b.probeConcurrency}` }];
  const hadKey = !!tmdbKey;
  if (typeof b.tmdbApiKey === 'string') tmdbKey = b.tmdbApiKey.trim();
  for (const k of ['scanInterval', 'probeConcurrency', 'imdbRefresh']) if (b[k] !== undefined) fx.settings[k] = b[k];
  Object.assign(fx.settings, { tmdbKeySet: !!tmdbKey, tmdbKeyHint: tmdbKey ? (tmdbKey.length < 8 ? '…' : '…' + tmdbKey.slice(-4)) : null });
  fx.status.tmdbConfigured = !!tmdbKey;
  if (!hadKey && tmdbKey) scan();
  return [200, fx.settings];
}

const PORT = Number(process.env.PORT || 8081);
const DELAY = Number(process.env.DELAY || 0);
const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.json': 'application/json', '.webmanifest': 'application/manifest+json', '.png': 'image/png', '.svg': 'image/svg+xml' };
const ORDER = ['4K UHD Remux', '1080p Blu-ray Remux', '4K Encode', '1080p Encode', '720p Encode', 'SD'];

const send = (res, code, body) => {
  res.writeHead(code, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' });
  res.end(JSON.stringify(body));
};
const desc = k => (a, b) => (a[k] == null) - (b[k] == null) || (b[k] ?? 0) - (a[k] ?? 0);
const SORT = {
  size: desc('totalSize'), rating: desc('imdbRating'), myRating: desc('personalRating'), bitrate: desc('bitrate'),
  year: desc('year'), title: (a, b) => a.title.localeCompare(b.title),
  runtime: (a, b) => (a.runtime == null) - (b.runtime == null) || a.runtime - b.runtime,
  added: (a, b) => b.addedAt.localeCompare(a.addedAt),
  watched: (a, b) => (a.watchedAt == null) - (b.watchedAt == null) || (b.watchedAt ?? '').localeCompare(a.watchedAt ?? ''),
};

function list(params) {
  const q = (params.get('q') || '').toLowerCase(), type = params.get('type'), watched = params.get('watched');
  const sort = params.get('sort') || 'size';
  if (!SORT[sort]) return null;
  return fx.movies.filter(m => {
    if (type && !m.movieTypes.includes(type)) return false;
    if (watched === 'yes' && !m.watchedAt) return false;
    if (watched === 'no' && m.watchedAt) return false;
    if (!q) return true;
    const d = fx.details[m.id];
    return [m.title, d?.originalTitle, ...(d?.files ?? []).map(f => f.filename)].some(s => s?.toLowerCase().includes(q));
  }).sort(SORT[sort]);
}

let scanTimer = null;
function scan() {
  if (fx.status.scanning) return;
  Object.assign(fx.status, { scanning: true, probe: { done: 0, total: fx.status.fileCount } });
  scanTimer = setInterval(() => {
    fx.status.probe.done = Math.min(fx.status.probe.total, fx.status.probe.done + 3);
    if (fx.status.probe.done >= fx.status.probe.total) {
      clearInterval(scanTimer);
      Object.assign(fx.status, { scanning: false, lastScanAt: new Date().toISOString() });
    }
  }, 1000);
}

async function body(req) {
  let s = '';
  for await (const c of req) s += c;
  try { return JSON.parse(s || '{}'); } catch { return null; }
}

async function apiRoute(req, res, url) {
  const p = url.pathname.slice(4);
  let m;
  if (req.method === 'GET' && p === '/status') return send(res, 200, fx.status);
  if (req.method === 'GET' && p === '/insights') return send(res, 200, fx.insights);
  if (req.method === 'GET' && p === '/unmatched') return send(res, 200, fx.unmatched);
  if (req.method === 'POST' && p === '/scan') { scan(); return send(res, 202, { scanning: true }); }
  if (req.method === 'GET' && p === '/settings') return send(res, 200, fx.settings);
  if (req.method === 'PUT' && p === '/settings') return send(res, ...putSettings(await body(req)));
  if (req.method === 'POST' && p === '/settings/tmdb/test') {
    const key = (await body(req))?.tmdbApiKey?.trim() || tmdbKey;
    if (!key) return send(res, 200, { ok: false, error: 'No key entered and none is saved.' });
    return send(res, 200, key === 'good' || key === tmdbKey ? { ok: true, error: null } : { ok: false, error: 'TMDB rejected the key.' });
  }
  if (req.method === 'GET' && p === '/movies') {
    const out = list(url.searchParams);
    return out ? send(res, 200, out) : send(res, 400, { error: `unknown sort “${url.searchParams.get('sort')}”` });
  }
  if ((m = p.match(/^\/movies\/([^/]+)(?:\/(watched|rating))?$/))) {
    const id = decodeURIComponent(m[1]);
    const summary = fx.movies.find(x => x.id === id);
    if (!summary) return send(res, 404, { error: 'movie not found' });
    if (!m[2] && req.method === 'GET') return send(res, 200, { ...fx.details[id], ...summary });
    if (m[2] && req.method === 'POST') {
      const b = await body(req);
      if (summary.tmdbId == null) return send(res, 409, { error: 'unmatched files have no watch state or rating' });
      if (m[2] === 'watched') {
        if (typeof b?.watched !== 'boolean') return send(res, 400, { error: 'body must be {watched: bool}' });
        summary.watchedAt = b.watched ? new Date().toISOString().replace(/\.\d+Z$/, 'Z') : null;
      } else {
        if (!Number.isInteger(b?.rating) || b.rating < 0 || b.rating > 5) return send(res, 400, { error: 'rating must be an integer 0–5' });
        summary.personalRating = b.rating || null;
      }
      return send(res, 200, summary);
    }
  }
  send(res, ['GET', 'POST', 'PUT'].includes(req.method) ? 404 : 405, { error: `no route for ${req.method} ${url.pathname}` });
}

createServer(async (req, res) => {
  const url = new URL(req.url, 'http://x');
  if (DELAY && url.pathname.startsWith('/api/')) await new Promise(r => setTimeout(r, DELAY));
  if (url.pathname.startsWith('/api/')) return apiRoute(req, res, url);
  const rel = url.pathname === '/' ? 'index.html' : normalize(decodeURIComponent(url.pathname)).replace(/^[/\\]+/, '');
  if (rel.startsWith('..') || rel.startsWith('dev') || rel.startsWith('test')) { res.writeHead(404); return res.end(); }
  try {
    let data = await readFile(join(root, rel));
    if (rel === 'index.html') data = data.toString().replaceAll('__VERSION__', 'dev');
    res.writeHead(200, { 'Content-Type': TYPES[extname(rel)] || 'application/octet-stream', 'Cache-Control': 'no-cache' });
    res.end(data);
  } catch {
    res.writeHead(404, { 'Content-Type': 'text/plain' });
    res.end('not found');
  }
}).listen(PORT, () => console.log(`Movie Stats dev server on http://localhost:${PORT}`));
