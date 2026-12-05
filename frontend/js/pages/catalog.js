// Главная страница: поиск объявлений с фильтрами (ФТ-4) и список результатов.

import { api } from '../api.js';
import { h, photo, formatPrice, factsLine, relativeDate, plural, emptyState, rating, KIND_LABELS } from '../ui.js';
import { loadFavorites, favButton } from '../favorites.js';

const PER_PAGE = 10;
const SORTS = [
  ['new', 'Сначала новые'],
  ['price_asc', 'Сначала дешевле'],
  ['price_desc', 'Сначала дороже'],
  ['area_desc', 'Сначала просторные'],
  ['rating', 'По рейтингу'],
];
const ROOMS = [['0', 'Студия'], ['1', '1'], ['2', '2'], ['3', '3'], ['4', '4+']];
const FILTER_KEYS = ['q', 'city', 'kind', 'rooms', 'min_price', 'max_price', 'sort', 'page'];

export async function catalogPage({ query, navigate }) {
  const f = {
    q: query.get('q') || '',
    city: query.get('city') || '',
    kind: query.get('kind') || '',
    rooms: (query.get('rooms') || '').split(',').filter(Boolean),
    min_price: query.get('min_price') || '',
    max_price: query.get('max_price') || '',
    sort: query.get('sort') || 'new',
    page: Math.max(1, Number(query.get('page')) || 1),
  };

  const apiQuery = toQuery(f);
  apiQuery.set('per_page', PER_PAGE);
  const [cities, result] = await Promise.all([api.get('/cities'), api.get(`/properties?${apiQuery}`), loadFavorites()]);

  // Переход с новыми фильтрами: состояние поиска хранится в адресе, поэтому работает кнопка «Назад».
  const go = (changes) => navigate(`/?${toQuery({ ...f, page: 1, ...changes })}`);

  return h('div', { class: 'page' },
    searchPanel(f, cities, go),
    results(f, result, go),
  );
}

function toQuery(f) {
  const q = new URLSearchParams();
  for (const key of FILTER_KEYS) {
    const value = Array.isArray(f[key]) ? f[key].join(',') : f[key];
    if (value && !(key === 'sort' && value === 'new') && !(key === 'page' && value === 1)) q.set(key, value);
  }
  return q;
}

function searchPanel(f, cities, go) {
  const rooms = new Set(f.rooms);
  const city = h('select', { name: 'city', 'aria-label': 'Город' },
    h('option', { value: '' }, 'Все города'),
    cities.map((c) => h('option', { value: c.city, selected: c.city === f.city }, c.city)));
  const kind = h('select', { name: 'kind', 'aria-label': 'Тип жилья' },
    h('option', { value: '' }, 'Любое жильё'),
    Object.entries(KIND_LABELS).map(([value, text]) => h('option', { value, selected: value === f.kind }, text)));
  const min = h('input', { type: 'number', name: 'min_price', min: 0, step: 1000, placeholder: 'от', value: f.min_price, 'aria-label': 'Цена от' });
  const max = h('input', { type: 'number', name: 'max_price', min: 0, step: 1000, placeholder: 'до', value: f.max_price, 'aria-label': 'Цена до' });
  const q = h('input', { type: 'search', name: 'q', value: f.q, placeholder: 'Улица, метро, «балкон», «с животными»…', 'aria-label': 'Поиск по тексту' });

  const chips = ROOMS.map(([value, text]) => {
    const chip = h('button', {
      type: 'button',
      class: rooms.has(value) ? 'chip active' : 'chip',
      'aria-pressed': String(rooms.has(value)),
      onClick: () => {
        rooms.has(value) ? rooms.delete(value) : rooms.add(value);
        chip.classList.toggle('active');
        chip.setAttribute('aria-pressed', String(rooms.has(value)));
      },
    }, text);
    return chip;
  });

  const form = h('form', {
    class: 'search-panel',
    onSubmit: (e) => {
      e.preventDefault();
      go({ q: q.value.trim(), city: city.value, kind: kind.value, rooms: [...rooms].sort(), min_price: min.value, max_price: max.value });
    },
  },
    h('div', { class: 'search-field search-q' }, h('span', { class: 'search-label' }, 'Что ищем'), q),
    h('div', { class: 'search-field' }, h('span', { class: 'search-label' }, 'Город'), city),
    h('div', { class: 'search-field' }, h('span', { class: 'search-label' }, 'Тип'), kind),
    h('div', { class: 'search-field search-rooms' }, h('span', { class: 'search-label' }, 'Комнаты'), h('div', { class: 'chips' }, chips)),
    h('div', { class: 'search-field search-price' }, h('span', { class: 'search-label' }, 'Цена, ₽/мес'), h('div', { class: 'price-range' }, min, max)),
    h('button', { type: 'submit', class: 'btn btn-primary btn-lg search-submit' }, 'Найти'),
  );

  const popular = cities.slice(0, 6);
  return h('section', { class: 'hero' },
    h('h1', null, 'Аренда квартир, комнат и домов'),
    h('p', { class: 'hero-sub' }, 'Без посредников: заявка арендодателю, договор и график платежей — в одном месте.'),
    form,
    popular.length > 0 && h('div', { class: 'popular' },
      h('span', { class: 'muted' }, 'Популярные города:'),
      popular.map((c) => h('button', { type: 'button', class: 'link-chip', onClick: () => go({ city: c.city }) },
        c.city, h('span', { class: 'muted' }, ` ${c.count}`)))),
  );
}

function results(f, result, go) {
  const hasFilters = f.q || f.city || f.kind || f.rooms.length || f.min_price || f.max_price;
  const sort = h('select', { 'aria-label': 'Сортировка', onChange: (e) => go({ sort: e.target.value }) },
    SORTS.map(([value, text]) => h('option', { value, selected: value === f.sort }, text)));

  const header = h('div', { class: 'results-head' },
    h('h2', null, result.total
      ? `Найдено ${result.total.toLocaleString('ru-RU')} ${plural(result.total, ['объявление', 'объявления', 'объявлений'])}`
      : 'Ничего не найдено'),
    h('div', { class: 'results-tools' },
      hasFilters && h('button', { type: 'button', class: 'btn btn-ghost btn-sm', onClick: () => go({ q: '', city: '', kind: '', rooms: [], min_price: '', max_price: '' }) }, 'Сбросить фильтры'),
      result.total > 0 && sort),
  );

  if (result.items.length === 0) {
    return h('section', { class: 'results' }, header,
      emptyState('Подходящих объявлений нет', 'Попробуйте изменить фильтры или выбрать другой город.'));
  }
  return h('section', { class: 'results' }, header,
    h('div', { class: 'listings' }, result.items.map(card)),
    pagination(result, (page) => go({ ...f, page })));
}

function card(p) {
  const url = `#/property/${p.id}`;
  return h('article', { class: 'listing' },
    h('div', { class: 'listing-photo' }, h('a', { href: url, tabindex: '-1', 'aria-hidden': 'true' }, photo(p)), favButton(p)),
    h('div', { class: 'listing-body' },
      h('a', { href: url, class: 'listing-title' }, p.title),
      h('div', { class: 'listing-facts' }, factsLine(p), p.review_count > 0 && ' · ', rating(p, { compact: true })),
      h('div', { class: 'listing-address' }, `${p.city}, ${p.address}`),
      p.description && h('p', { class: 'listing-desc' }, p.description),
      h('div', { class: 'listing-meta' },
        h('span', null, p.owner_name),
        h('span', null, relativeDate(p.created_at)))),
    h('div', { class: 'listing-side' },
      h('div', { class: 'listing-price' }, formatPrice(p.price_month), h('span', null, '/мес')),
      h('div', { class: 'muted small' }, `${formatPrice(Math.round(p.price_month / p.area_m2))} за м²`),
      h('a', { href: url, class: 'btn btn-outline btn-sm' }, 'Подробнее')),
  );
}

function pagination({ total, page, per_page: perPage }, goPage) {
  const pages = Math.ceil(total / perPage);
  if (pages <= 1) return null;
  const nums = [];
  for (let i = Math.max(1, page - 3); i <= Math.min(pages, page + 3); i++) nums.push(i);
  return h('nav', { class: 'pagination', 'aria-label': 'Страницы' },
    h('button', { class: 'page-btn', disabled: page === 1, onClick: () => goPage(page - 1) }, '← Назад'),
    nums.map((n) => h('button', { class: n === page ? 'page-btn active' : 'page-btn', 'aria-current': n === page ? 'page' : null, onClick: () => goPage(n) }, n)),
    h('button', { class: 'page-btn', disabled: page === pages, onClick: () => goPage(page + 1) }, 'Вперёд →'),
  );
}
