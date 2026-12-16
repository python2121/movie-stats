// The whole movie list, fetched once and shared by Library and Posters;
// search, type filter and sort all run here so typing never waits on the
// network. The server's `?sort=size` order is the base: every other mode
// stable-sorts a copy of it, which reproduces internal/rows' size tie-break.
import { getMovies, getStatus } from './api.js';

const RECHECK_MS = 30_000;

let all = null;
let status = null;
let stamp = null;
let inflight = null;
let checkedAt = 0;
let gen = 0;
const sorted = new Map();
const listeners = new Set();

export const onUpdate = fn => { listeners.add(fn); return () => listeners.delete(fn); };
export const generation = () => gen;
export const loaded = () => all != null;
export const lastStatus = () => status;
export const find = id => all?.find(m => m.id === id) ?? null;

// A scan in progress gets its own stamp so the list refetches once it ends.
const stampOf = s => (s.scanning ? 'scanning' : s.lastScanAt ?? '');

function replace(list, s) {
  all = Array.isArray(list) ? list : [];
  if (s) { status = s; stamp = stampOf(s); }
  checkedAt = Date.now();
  sorted.clear();
  gen++;
  for (const fn of listeners) fn();
}

export function load() {
  if (all) return Promise.resolve(all);
  return fetchAll();
}

function fetchAll() {
  inflight ??= Promise.all([getMovies({ sort: 'size' }), getStatus({ quiet: true }).catch(() => null)])
    .then(([list, s]) => { replace(list, s); return all; })
    .finally(() => { inflight = null; });
  return inflight;
}

export const recheckDue = () => Date.now() - checkedAt >= RECHECK_MS;

// Called with a fresh /api/status; refetches when a scan finished since
// the list was cached.
export function noteStatus(s) {
  checkedAt = Date.now();
  if (!s) return;
  status = s;
  if (!all || stampOf(s) === stamp) return;
  fetchAll().catch(() => { /* toasted; the cached list stays */ });
}

// Forces the next view show to recheck the status.
export function invalidate() { checkedAt = 0; }

// A write answered with the row's fresh summary.
export function patch(summary) {
  if (!all || !summary) return;
  const i = all.findIndex(m => m.id === summary.id);
  if (i < 0) return;
  all = all.slice();
  all[i] = summary;
  sorted.clear();
  gen++;
  for (const fn of listeners) fn();
}

export function query({ sort, type, q }) {
  if (!all) return [];
  let list = sorted.get(sort);
  if (!list) {
    list = sortRows(all, sort);
    sorted.set(sort, list);
  }
  const terms = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!type && !terms.length) return list;
  return list.filter(m =>
    (!type || (type === 'Unknown' ? !m.movieTypes?.length : m.movieTypes?.includes(type))) &&
    (!terms.length || terms.every(t => searchText(m).includes(t))));
}

const searchText = m => m.searchText ?? `${m.title ?? ''}`.toLowerCase();

// Mirrors sortRows in internal/rows/rows.go. `list` must be in the
// server's size order. Title and added ties fall to the server's group
// order (first file by rel_path), approximated by firstRelPath.
export function sortRows(list, mode) {
  const by = COMPARE[mode];
  if (!by) return list;
  const keys = new Map(list.map(m => [m, KEY[mode]?.(m)]));
  return list.slice().sort((a, b) => by(a, b, keys.get(a), keys.get(b)));
}

const cmp = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
const groupOrder = (a, b) => cmp(a.firstRelPath ?? '', b.firstRelPath ?? '');
const desc = f => (a, b) => cmp(f(b), f(a));

const KEY = {
  title: m => sortKey(m.year != null ? `${m.title} (${m.year})` : m.title ?? ''),
  added: m => (m.addedAt ? Date.parse(m.addedAt) : -Infinity),
};

const COMPARE = {
  title: (a, b, ka, kb) => naturalCompare(ka, kb) || groupOrder(a, b),
  rating: desc(m => m.imdbRating ?? -1),
  myRating: (a, b) => cmp(b.personalRating ?? 0, a.personalRating ?? 0) || cmp(b.imdbRating ?? -1, a.imdbRating ?? -1),
  bitrate: desc(m => m.bitrate ?? -1),
  runtime: (a, b) => cmp(a.runtime ?? Infinity, b.runtime ?? Infinity),
  year: desc(m => m.year ?? 0),
  added: (a, b, ka, kb) => cmp(kb, ka) || groupOrder(a, b),
};

export function sortKey(display) {
  const t = display.toLowerCase();
  for (const a of ['the ', 'a ', 'an ']) if (t.startsWith(a)) return t.slice(a.length);
  return t;
}

// rows.NaturalLess: per-rune lowercase compare, digit runs by value.
const DIGIT = /\p{Nd}/u;
const lower = r => { const l = r.toLowerCase(); return l.length === r.length ? l : r; };
const utf8Len = cps => cps.reduce((n, c) => n + (c < '\x80' ? 1 : c < 'ࠀ' ? 2 : c.length > 1 ? 4 : 3), 0);

export function naturalCompare(a, b) {
  const A = Array.from(a), B = Array.from(b);
  let i = 0, j = 0;
  while (i < A.length && j < B.length) {
    if (DIGIT.test(A[i]) && DIGIT.test(B[j])) {
      let ei = i, ej = j;
      while (ei < A.length && DIGIT.test(A[ei])) ei++;
      while (ej < B.length && DIGIT.test(B[ej])) ej++;
      let si = i, sj = j;
      while (si < ei && A[si] === '0') si++;
      while (sj < ej && B[sj] === '0') sj++;
      const na = A.slice(si, ei), nb = B.slice(sj, ej);
      const la = utf8Len(na), lb = utf8Len(nb);
      if (la !== lb) return cmp(la, lb);
      const c = cmp(na.join(''), nb.join(''));
      if (c) return c;
      i = ei; j = ej;
      continue;
    }
    const la = lower(A[i]), lb = lower(B[j]);
    if (la !== lb) return cmp(la.codePointAt(0), lb.codePointAt(0));
    i++; j++;
  }
  return cmp(A.length - i, B.length - j);
}
