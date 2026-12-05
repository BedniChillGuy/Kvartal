// Избранное: множество id объявлений текущего пользователя и кнопка-сердечко.

import { api, session } from './api.js';
import { h, toast } from './ui.js';

let ids = null; // загружается один раз за сессию

window.addEventListener('session-change', () => { ids = null; });

export async function loadFavorites() {
  if (!session.user) return new Set();
  if (!ids) ids = new Set((await api.get('/favorites')).map((p) => p.id));
  return ids;
}

export function favButton(p, { large = false } = {}) {
  const active = () => ids?.has(p.id);
  const btn = h('button', {
    type: 'button',
    class: large ? 'fav fav-lg' : 'fav',
    onClick: async (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (!session.user) {
        location.hash = `/login?next=${encodeURIComponent(location.hash.slice(1) || '/')}`;
        return;
      }
      await loadFavorites();
      const on = !active();
      try {
        if (on) await api.put(`/favorites/${p.id}`); else await api.del(`/favorites/${p.id}`);
        if (on) ids.add(p.id); else ids.delete(p.id);
        update();
        toast(on ? 'Добавлено в избранное' : 'Убрано из избранного');
      } catch (err) {
        toast(err.message, 'error');
      }
    },
  });
  const update = () => {
    btn.classList.toggle('active', Boolean(active()));
    btn.setAttribute('aria-pressed', String(Boolean(active())));
    btn.setAttribute('aria-label', active() ? 'Убрать из избранного' : 'В избранное');
    btn.textContent = large ? (active() ? '♥ В избранном' : '♡ В избранное') : (active() ? '♥' : '♡');
  };
  update();
  return btn;
}
