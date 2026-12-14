// Port of MovieStatsPhone/App/PlaybackSettings.swift. Pure functions; the
// Settings view owns persistence (localStorage).

export const PLAYERS = {
  vlc: { name: 'VLC', base: 'vlc-x-callback://x-callback-url/stream' },
  infuse: { name: 'Infuse', base: 'infuse://x-callback-url/play' },
};

const MASK_TOKEN = 'PASSWORD-MASK';

// Strict set: only unreserved characters survive (RFC 3986 §2.3).
export function strictEncode(s) {
  return encodeURIComponent(s).replace(/[!'()*]/g, c => '%' + c.charCodeAt(0).toString(16).toUpperCase());
}

// `smb://user@host/share/sub`, `host/share`, `smb://[fd7a::1]/share` →
// {host, path: ['share', 'sub'], user}. Returns null without host + share.
export function parseBase(base) {
  let s = String(base ?? '').trim().replace(/^smb:\/\//i, '');
  const slash = s.indexOf('/');
  let authority = slash < 0 ? s : s.slice(0, slash);
  const path = (slash < 0 ? '' : s.slice(slash + 1)).split('/').filter(Boolean);
  let user = null;
  const at = authority.lastIndexOf('@');
  if (at >= 0) {
    user = safeDecode(authority.slice(0, at).split(':')[0]) || null;
    authority = authority.slice(at + 1);
  }
  let host = authority.trim();
  // A bare IPv6 literal (Tailscale hands out fd7a:… next to 100.x) must be
  // bracketed; a single colon is host:port and stays as is.
  if (!host.startsWith('[') && (host.match(/:/g) || []).length >= 2) host = `[${host}]`;
  if (!host || !path.length) return null;
  return { host, path, user };
}

const safeDecode = s => { try { return decodeURIComponent(s); } catch { return s; } };

export function isConfigured(settings) {
  return parseBase(settings?.baseURL) !== null;
}

function build(settings, relPath, password) {
  const base = parseBase(settings?.baseURL);
  if (!base || !relPath) return null;
  const user = (settings.username ?? '').trim() || base.user || '';
  let auth = '';
  if (user) {
    auth = encodeURIComponent(user);
    if (password) auth += ':' + password;
    auth += '@';
  }
  const segments = [...base.path, ...String(relPath).split('/').filter(Boolean)];
  return `smb://${auth}${base.host}/${segments.map(encodeURIComponent).join('/')}`;
}

// `smb://user:pass@host/share/sub/<relPath>`, every component percent-encoded.
export function streamURL(settings, relPath) {
  const pw = settings?.password ? encodeURIComponent(settings.password) : '';
  return build(settings, relPath, pw);
}

// Both players decode `url` exactly once, so the stream URL (already
// carrying its own path encoding) is encoded again, strictly, so a `&` or
// `=` in a title can't split the query.
export function playerURL(settings, relPath) {
  return wrap(settings, streamURL(settings, relPath));
}

// Masked variants for showing in Settings. The token is all unreserved
// characters, so it survives both encodings verbatim.
export function displayStreamURL(settings, relPath) {
  return unmask(build(settings, relPath, settings?.password ? MASK_TOKEN : ''));
}

export function displayPlayerURL(settings, relPath) {
  return unmask(wrap(settings, build(settings, relPath, settings?.password ? MASK_TOKEN : '')));
}

function wrap(settings, stream) {
  const player = PLAYERS[settings?.player] ?? PLAYERS.vlc;
  return stream && `${player.base}?url=${strictEncode(stream)}`;
}

const unmask = s => s && s.replaceAll(MASK_TOKEN, '••••');
