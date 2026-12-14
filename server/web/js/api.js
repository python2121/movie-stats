export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

export function toast(message, { error = false, ms = 4000 } = {}) {
  const host = document.getElementById('toasts');
  if (!host) return;
  const el = document.createElement('div');
  el.className = error ? 'toast error' : 'toast';
  el.textContent = message;
  host.append(el);
  while (host.children.length > 3) host.firstElementChild.remove();
  setTimeout(() => el.remove(), ms);
}

// Every request goes through here: non-2xx → `{error}` message as a toast and
// a thrown ApiError, so views only handle their own empty/error state.
// Pass `quiet: true` for background polls that shouldn't toast.
export async function api(path, { method = 'GET', body, signal, quiet = false } = {}) {
  let res;
  try {
    res = await fetch('/api' + path, {
      method,
      signal,
      headers: body === undefined ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    if (e.name === 'AbortError') throw e;
    const err = new ApiError("Can't reach the server.", 0);
    if (!quiet) toast(err.message, { error: true });
    throw err;
  }
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* non-JSON error page */ }
  if (!res.ok) {
    const err = new ApiError(data?.error || `${res.status} ${res.statusText || 'error'}`.trim(), res.status);
    if (!quiet) toast(err.message, { error: true });
    throw err;
  }
  return data;
}

const qs = params => {
  const s = new URLSearchParams(Object.entries(params).filter(([, v]) => v !== '' && v != null)).toString();
  return s ? '?' + s : '';
};

export const getStatus = opts => api('/status', opts);
export const getMovies = (params, opts) => api('/movies' + qs(params), opts);
export const getMovie = (id, opts) => api('/movies/' + encodeURIComponent(id), opts);
export const setWatched = (id, watched) => api(`/movies/${encodeURIComponent(id)}/watched`, { method: 'POST', body: { watched } });
export const setRating = (id, rating) => api(`/movies/${encodeURIComponent(id)}/rating`, { method: 'POST', body: { rating } });
export const startScan = () => api('/scan', { method: 'POST' });
export const getInsights = opts => api('/insights', opts);
export const getUnmatched = opts => api('/unmatched', opts);
export const getSettings = opts => api('/settings', opts);
export const putSettings = body => api('/settings', { method: 'PUT', body });
export const testTMDBKey = tmdbApiKey => api('/settings/tmdb/test', { method: 'POST', body: tmdbApiKey ? { tmdbApiKey } : {} });
