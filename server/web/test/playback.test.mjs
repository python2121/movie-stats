import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseBase, isConfigured, streamURL, playerURL, displayStreamURL, displayPlayerURL, strictEncode } from '../js/playback.js';

const base = { baseURL: 'smb://nas/Media/movies', username: 'andrew', password: 'secret', player: 'vlc' };
const rel = 'Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949}.mkv';

// Mirrors what a player does: one decode of the `url` query parameter.
const decodedParam = u => decodeURIComponent(u.slice(u.indexOf('?url=') + 5));

test('parseBase splits host, share path and user', () => {
  assert.deepEqual(parseBase('smb://andrew@nas/Media/movies'), { host: 'nas', path: ['Media', 'movies'], user: 'andrew' });
  assert.deepEqual(parseBase('nas.local/Media/'), { host: 'nas.local', path: ['Media'], user: null });
  assert.deepEqual(parseBase('SMB://nas//Media'), { host: 'nas', path: ['Media'], user: null });
});

test('parseBase requires a host and a share', () => {
  for (const s of ['', '   ', 'smb://', 'smb://nas', 'smb://nas/', null, undefined]) assert.equal(parseBase(s), null, String(s));
  assert.equal(isConfigured({ baseURL: 'smb://nas' }), false);
  assert.equal(isConfigured(base), true);
});

test('bare IPv6 host is bracketed, bracketed and host:port are kept', () => {
  assert.equal(parseBase('smb://fd7a:115c:a1e0::1/Media').host, '[fd7a:115c:a1e0::1]');
  assert.equal(parseBase('smb://[fd7a::1]/Media').host, '[fd7a::1]');
  assert.equal(parseBase('nas:445/Media').host, 'nas:445');
  assert.equal(streamURL({ baseURL: 'fd7a::1/Media' }, 'a.mkv'), 'smb://[fd7a::1]/Media/a.mkv');
});

test('stream URL encodes each path segment, user and password', () => {
  assert.equal(streamURL(base, rel),
    'smb://andrew:secret@nas/Media/movies/Heat%20(1995)%20%7Btmdb-949%7D/Heat%20(1995)%20%7Btmdb-949%7D.mkv');
  assert.equal(streamURL({ ...base, username: 'a@b', password: 'p:w/@ %' }, 'x.mkv'),
    'smb://a%40b:p%3Aw%2F%40%20%25@nas/Media/movies/x.mkv');
});

test('no username means no credentials; password needs a username', () => {
  assert.equal(streamURL({ baseURL: 'nas/Media', password: 'pw' }, 'x.mkv'), 'smb://nas/Media/x.mkv');
  assert.equal(streamURL({ baseURL: 'nas/Media', username: 'u' }, 'x.mkv'), 'smb://u@nas/Media/x.mkv');
});

test('username falls back to the one in the base URL; explicit field wins', () => {
  assert.equal(streamURL({ baseURL: 'smb://andrew@nas/Media' }, 'x.mkv'), 'smb://andrew@nas/Media/x.mkv');
  assert.equal(streamURL({ baseURL: 'smb://andrew@nas/Media', username: ' bob ' }, 'x.mkv'), 'smb://bob@nas/Media/x.mkv');
});

test('unconfigured or missing path yields null', () => {
  assert.equal(streamURL({ baseURL: '' }, 'x.mkv'), null);
  assert.equal(streamURL(base, ''), null);
  assert.equal(playerURL({}, 'x.mkv'), null);
});

test('VLC and Infuse player URLs', () => {
  const v = playerURL(base, 'x.mkv');
  assert.equal(v, 'vlc-x-callback://x-callback-url/stream?url=smb%3A%2F%2Fandrew%3Asecret%40nas%2FMedia%2Fmovies%2Fx.mkv');
  const i = playerURL({ ...base, player: 'infuse' }, 'x.mkv');
  assert.ok(i.startsWith('infuse://x-callback-url/play?url=smb%3A%2F%2F'));
  assert.ok(!v.includes('x-success'));
  assert.equal(playerURL({ ...base, player: 'bogus' }, 'x.mkv'), v);
});

test('& and = in a title cannot split the query; one decode restores the stream URL', () => {
  const r = 'Fast & Furious = Fun (2009)/Fast & Furious.mkv';
  const u = playerURL(base, r);
  const query = u.slice(u.indexOf('?') + 1);
  assert.equal(query.split('&').length, 1);
  assert.equal(query.split('=').length, 2);
  assert.equal(decodedParam(u), streamURL(base, r));
  assert.ok(streamURL(base, r).includes('Fast%20%26%20Furious'));
});

test('percent, hash, question mark and unicode survive the double encoding', () => {
  const r = '100% Wolf #2? Amélie/Amélie [2160p].mkv';
  const s = streamURL(base, r);
  assert.ok(s.includes('100%25%20Wolf%20%232%3F%20Am%C3%A9lie/'));
  assert.equal(decodedParam(playerURL(base, r)), s);
  assert.ok(playerURL(base, r).includes('100%2525'));
});

test('strict encoding leaves only unreserved characters', () => {
  assert.equal(strictEncode("a-b_c.d~e!'()*&=+/:@"), "a-b_c.d~e%21%27%28%29%2A%26%3D%2B%2F%3A%40");
});

test('display URLs mask the password', () => {
  assert.equal(displayStreamURL(base, 'x.mkv'), 'smb://andrew:••••@nas/Media/movies/x.mkv');
  const d = displayPlayerURL(base, 'x.mkv');
  assert.ok(d.includes('andrew%3A••••%40nas') && !d.includes('secret'));
  assert.equal(displayStreamURL({ ...base, password: '' }, 'x.mkv'), 'smb://andrew@nas/Media/movies/x.mkv');
});
