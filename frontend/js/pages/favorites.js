// Избранные объявления.

import { api } from '../api.js';
import { h, photo, formatPrice, factsLine, emptyState, rating } from '../ui.js';
import { loadFavorites, favButton } from '../favorites.js';

export async function favoritesPage() {
  const [items] = await Promise.all([api.get('/favorites'), loadFavorites()]);
  return h('div', { class: 'page' },
    h('div', { class: 'page-head' },
      h('div', null, h('h1', null, 'Избранное'), h('p', { class: 'muted' }, 'Объявления, отмеченные сердечком.'))),
    items.length
      ? h('div', { class: 'tiles' }, items.map((p) => h('article', { class: 'tile' },
        h('div', { class: 'tile-photo' }, h('a', { href: `#/property/${p.id}`, tabindex: '-1', 'aria-hidden': 'true' }, photo(p)), favButton(p)),
        h('div', { class: 'tile-body' },
          h('div', { class: 'tile-price' }, formatPrice(p.price_month), h('span', null, '/мес')),
          h('a', { href: `#/property/${p.id}`, class: 'listing-title' }, p.title),
          h('div', { class: 'muted small' }, factsLine(p)),
          h('div', { class: 'muted small' }, `${p.city}, ${p.address}`),
          rating(p, { compact: true }),
          !p.is_active && h('span', { class: 'badge badge-muted' }, 'Снято с публикации')))))
      : emptyState('В избранном пусто', 'Нажмите ♡ на карточке объявления, чтобы сохранить его.', h('a', { href: '#/', class: 'btn btn-primary' }, 'К поиску')),
  );
}
