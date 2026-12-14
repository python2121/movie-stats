const UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];

// Decimal units like the iPhone app: "141.6 GB". `digits` applies above bytes.
export function bytes(n, digits = 1) {
  if (n == null || !Number.isFinite(Number(n))) return '—';
  let v = Number(n), i = 0;
  while (v >= 1000 && i < UNITS.length - 1) { v /= 1000; i++; }
  return `${v.toFixed(i === 0 ? 0 : digits)} ${UNITS[i]}`;
}

export function runtime(minutes) {
  if (!minutes || minutes <= 0) return null;
  const h = Math.floor(minutes / 60), m = minutes % 60;
  if (h > 0) return m > 0 ? `${h}h ${m}m` : `${h}h`;
  return `${m}m`;
}

export function totalRuntime(minutes) {
  if (!minutes || minutes <= 0) return '—';
  const d = Math.floor(minutes / 1440), h = Math.floor((minutes % 1440) / 60);
  return d > 0 ? `${d}d ${h}h` : `${h}h ${minutes % 60}m`;
}

export function votes(n) {
  if (n == null) return null;
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`;
  if (n >= 1e3) return `${Math.floor(n / 1e3)}K`;
  return String(n);
}

export const rating = r => (r == null || !Number.isFinite(Number(r)) ? null : Number(r).toFixed(1));

const parse = iso => {
  if (!iso) return null;
  // A bare date (TMDB release date) is a calendar day, not UTC midnight.
  const day = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  const d = day ? new Date(+day[1], day[2] - 1, +day[3]) : new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
};

export function date(iso) {
  const d = parse(iso);
  return d ? d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' }) : null;
}

export function dateTime(iso) {
  const d = parse(iso);
  return d ? d.toLocaleString(undefined, { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit' }) : null;
}

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
const STEPS = [[60, 'second'], [60, 'minute'], [24, 'hour'], [7, 'day'], [4.345, 'week'], [12, 'month'], [Infinity, 'year']];

export function relative(iso, now = Date.now()) {
  const d = parse(iso);
  if (!d) return null;
  let v = (d.getTime() - now) / 1000;
  for (const [size, unit] of STEPS) {
    if (Math.abs(v) < size) return rtf.format(Math.round(v), unit);
    v /= size;
  }
  return null;
}

export const count = n => (n == null ? '—' : Number(n).toLocaleString());
