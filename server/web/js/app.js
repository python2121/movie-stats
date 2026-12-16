import { start } from './router.js';

const routes = {
  library: () => import('./views/library.js'),
  posters: () => import('./views/posters.js'),
  movie: () => import('./views/detail.js'),
  insights: () => import('./views/insights.js'),
  settings: () => import('./views/settings.js'),
  unmatched: () => import('./views/unmatched.js'),
};

const TAB_FOR = { library: 'library', posters: 'posters', insights: 'insights', settings: 'settings', unmatched: 'settings' };
const tabs = document.querySelectorAll('.tabbar a');

// A failed TMDB image (offline, 404) is removed so its placeholder shows;
// one capture-phase listener instead of one per <img>.
document.addEventListener('error', e => {
  if (e.target instanceof HTMLImageElement) e.target.remove();
}, true);

// The poster flies between a list row or poster tile and the detail hero.
function shared(route, section, peer) {
  if (route.name === 'movie') return section.querySelector('.hero .poster');
  if (peer.name === 'movie' && peer.arg && (route.name === 'library' || route.name === 'posters')) {
    return section.querySelector(`a[href="${CSS.escape('#/movie/' + encodeURIComponent(peer.arg))}"] .ph`);
  }
  return null;
}

start(document.getElementById('main'), routes, {
  persistent: ['library', 'posters', 'insights', 'settings'],
  depth: { movie: 1, unmatched: 1 },
  shared,
  onRoute(name) {
    document.title = 'Movie Stats';
    for (const a of tabs) {
      if (a.dataset.tab === TAB_FOR[name]) a.setAttribute('aria-current', 'page');
      else a.removeAttribute('aria-current');
    }
  },
});

for (const a of tabs) {
  a.addEventListener('click', () => {
    if (a.getAttribute('href') === location.hash) window.scrollTo({ top: 0, behavior: 'smooth' });
  });
}
