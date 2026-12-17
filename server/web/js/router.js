// Hash router. Tab routes keep their DOM (and scroll position) between
// visits so returning from a detail page doesn't rebuild a long list; a view
// exposes `show()` to refresh itself when its data went stale meanwhile, and
// may expose `ready`, a promise for "first paint is worth showing".
const sections = new Map();
const scrolls = new Map();
let current = null;
let visits = 0;

export function parse(hash = location.hash) {
  const parts = hash.replace(/^#\/?/, '').split('/').filter(Boolean).map(p => {
    try { return decodeURIComponent(p); } catch { return p; }
  });
  return { name: parts[0] || 'library', arg: parts.slice(1).join('/') || null };
}

// Moving between depths (list → detail and back) animates with a view
// transition; html[data-nav] carries the direction for app.css, because
// Firefox's view transitions don't support transition types. Tab switches
// stay instant, as native tab bars are. A back swipe the browser already
// animated (iOS Safari's edge swipe, a trackpad swipe) is not animated twice.
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
const UPDATE_BUDGET_MS = 500;
let browserAnimated = false;
let navToken = 0;
let settling = Promise.resolve();
// Resolves once no page transition is running. WebKit ends any running
// transition of a registered custom property the moment a view transition
// finishes, so a view that eases one in waits for this first.
export const settled = () => settling;
addEventListener('popstate', e => { browserAnimated = !!e.hasUAVisualTransition; });

const onScreen = el => {
  const r = el?.getBoundingClientRect();
  return !!r && r.width > 0 && r.bottom > 0 && r.top < innerHeight;
};

export function start(main, routes, { fallback = 'library', persistent = [], depth = {}, shared, onRoute } = {}) {
  // Scroll is restored per route below. The browser's own restoration would
  // scroll the outgoing page to the incoming one's offset before hashchange,
  // so a back transition would start from a jumped detail page.
  if ('scrollRestoration' in history) history.scrollRestoration = 'manual';
  // Swaps the visible section. Resolves when the swap is complete; calls
  // `ready` once the new view is worth capturing for a transition.
  async function swap({ name, arg }, ready = () => {}) {
    if (current) {
      scrolls.set(current.key, window.scrollY);
      if (current.persistent) {
        current.section.hidden = true;
        current.instance?.hide?.();
      } else {
        current.instance?.destroy?.();
        current.section.remove();
      }
    }
    const key = arg ? `${name}/${arg}` : name;
    const keep = persistent.includes(name);
    onRoute?.(name);
    let entry = keep ? sections.get(name) : null;
    if (entry) {
      entry.section.hidden = false;
      entry.route = { name, arg };
      current = entry;
      window.scrollTo(0, scrolls.get(key) ?? 0);
      ready();
      await entry.instance?.show?.();
      if (current === entry) window.scrollTo(0, scrolls.get(key) ?? 0);
      return;
    }
    const section = document.createElement('section');
    section.dataset.route = name;
    main.append(section);
    entry = { key, route: { name, arg }, section, persistent: keep, instance: null };
    current = entry;
    if (keep) sections.set(name, entry);
    window.scrollTo(0, 0);
    const mod = await routes[name]();
    if (!keep && current !== entry) return ready();
    entry.instance = mod.render(section, arg) ?? null;
    if (current !== entry) entry.instance?.hide?.();
    await entry.instance?.ready;
    ready();
  }

  function animate(route, dir) {
    const from = current;
    const token = ++navToken;
    const named = [];
    const name = el => {
      if (!onScreen(el)) return;
      el.style.viewTransitionName = 'shared';
      named.push(el);
    };
    name(shared?.(from.route, from.section, route));
    document.documentElement.dataset.nav = dir > 0 ? 'forward' : 'back';
    const vt = document.startViewTransition(() => new Promise(resolve => {
      let done = false;
      const ready = () => {
        if (done) return;
        done = true;
        if (current && current !== from) name(shared?.(route, current.section, from.route));
        resolve();
      };
      setTimeout(ready, UPDATE_BUDGET_MS);
      swap(route, ready).catch(ready);
    }));
    vt.ready.catch(() => {});
    settling = vt.finished.catch(() => {}).finally(() => {
      for (const el of named) el.style.viewTransitionName = '';
      if (token === navToken) delete document.documentElement.dataset.nav;
    });
  }

  function go() {
    visits++;
    const skip = browserAnimated;
    browserAnimated = false;
    const route = parse();
    if (!routes[route.name]) { location.replace('#/' + fallback); return; }
    const dir = current ? Math.sign((depth[route.name] ?? 0) - (depth[current.route.name] ?? 0)) : 0;
    if (!dir || skip || reducedMotion.matches || document.hidden || !document.startViewTransition) {
      swap(route);
      return;
    }
    animate(route, dir);
  }
  window.addEventListener('hashchange', go);
  go();
}

// Back within the app when there is an in-app page to return to; a detail
// page opened directly (shared link, home-screen relaunch) falls back.
export function back(fallback = '#/library') {
  if (visits > 1) history.back();
  else location.hash = fallback;
}
