// Общие помощники интерфейса: создание элементов, форматирование, уведомления.

// h('div', { class: 'card', onClick: fn }, 'текст', h('span'))
// Текст всегда вставляется как textContent, поэтому данные пользователей
// не могут внедрить HTML-код на страницу (защита от XSS).
const PROPS = new Set(['value', 'checked', 'selected', 'disabled', 'required', 'hidden', 'htmlFor']);

export function h(tag, props, ...children) {
  const el = document.createElement(tag);
  for (const [key, value] of Object.entries(props || {})) {
    if (value === null || value === undefined || value === false) continue;
    if (key === 'class') el.className = value;
    else if (key.startsWith('on') && typeof value === 'function') el.addEventListener(key.slice(2).toLowerCase(), value);
    else if (PROPS.has(key)) el[key] = value;
    else el.setAttribute(key, value === true ? '' : value);
  }
  append(el, children);
  return el;
}

function append(el, children) {
  for (const child of children.flat(Infinity)) {
    if (child === null || child === undefined || child === false) continue;
    el.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
}

export const KIND_LABELS = { apartment: 'Квартира', room: 'Комната', house: 'Дом' };

export const STATUS = {
  pending: { text: 'На рассмотрении', cls: 'badge-warn' },
  approved: { text: 'Одобрена', cls: 'badge-ok' },
  rejected: { text: 'Отклонена', cls: 'badge-muted' },
  active: { text: 'Действует', cls: 'badge-ok' },
  finished: { text: 'Завершён', cls: 'badge-muted' },
  new: { text: 'Новая', cls: 'badge-warn' },
  in_progress: { text: 'В работе', cls: 'badge-info' },
  done: { text: 'Выполнена', cls: 'badge-ok' },
};

export function badge(status) {
  const s = STATUS[status] || { text: status, cls: 'badge-muted' };
  return h('span', { class: `badge ${s.cls}` }, s.text);
}

const rub = new Intl.NumberFormat('ru-RU');
export const formatPrice = (n) => `${rub.format(n)} ₽`;
export const formatArea = (n) => `${String(n).replace('.', ',')} м²`;

export function plural(n, [one, few, many]) {
  const mod10 = n % 10;
  const mod100 = n % 100;
  if (mod10 === 1 && mod100 !== 11) return one;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

// '2026-12-01' → объект Date в местном времени (без сдвига часового пояса).
export function parseDate(s) {
  const [y, m, d] = s.slice(0, 10).split('-').map(Number);
  return new Date(y, m - 1, d);
}

const longDate = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric' });
const shortDate = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long' });
export const formatDate = (s) => longDate.format(parseDate(s)).replace(' г.', '');

export function relativeDate(iso) {
  const date = new Date(iso);
  const today = new Date();
  const days = Math.round((new Date(today.toDateString()) - new Date(date.toDateString())) / 86400000);
  if (days === 0) return 'сегодня';
  if (days === 1) return 'вчера';
  return date.getFullYear() === today.getFullYear() ? shortDate.format(date) : formatDate(iso);
}

export function todayISO(offsetDays = 0) {
  const d = new Date();
  d.setDate(d.getDate() + offsetDays);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

// «2-комн. квартира», «Студия», «Комната», «Дом, 4 комнаты»
export function roomsLabel(p) {
  if (p.kind === 'room') return 'Комната';
  if (p.kind === 'house') return p.rooms ? `Дом, ${p.rooms} ${plural(p.rooms, ['комната', 'комнаты', 'комнат'])}` : 'Дом';
  return p.rooms === 0 ? 'Студия' : `${p.rooms}-комн. квартира`;
}

export function factsLine(p) {
  const parts = [roomsLabel(p), formatArea(p.area_m2)];
  if (p.floor !== null && p.floor !== undefined) parts.push(`${p.floor} этаж`);
  return parts.join(' · ');
}

// Фотография объекта: обложка, если она загружена, иначе — рисованная заглушка.
export function photo(p, size = 'card') {
  if (p.cover_url) {
    return h('div', { class: `photo photo-${size}` },
      h('img', { src: p.cover_url, alt: p.title, loading: 'lazy', decoding: 'async' }),
      size === 'card' && p.photo_count > 1 && h('span', { class: 'photo-count' }, `${p.photo_count} фото`));
  }
  return placeholder(p, size);
}

// ★★★★☆ 4,3 · 12 отзывов
export function rating(p, { compact = false } = {}) {
  if (!p.review_count) return compact ? null : h('span', { class: 'muted small' }, 'Пока без отзывов');
  const value = p.rating_avg.toFixed(1).replace('.', ',');
  return h('span', { class: 'rating', title: `Средняя оценка ${value} из 5` },
    h('span', { class: 'stars', 'aria-hidden': 'true' }, stars(p.rating_avg)),
    h('strong', null, value),
    !compact && h('span', { class: 'muted' }, ` · ${p.review_count} ${plural(p.review_count, ['отзыв', 'отзыва', 'отзывов'])}`));
}

export const stars = (n) => '★'.repeat(Math.round(n)) + '☆'.repeat(5 - Math.round(n));

// Заглушка вместо фотографии: цвет и рисунок зависят от id и типа объекта.
// SVG собирается только из чисел и констант, пользовательских данных в нём нет.
function placeholder(p, size) {
  const hue = (p.id * 47) % 360;
  const building = {
    apartment: '<rect x="70" y="40" width="60" height="90" rx="3" fill="#fff" opacity=".95"/>' +
      [0, 1, 2, 3].map((r) => [0, 1, 2].map((c) => `<rect x="${78 + c * 17}" y="${50 + r * 19}" width="10" height="11" rx="1.5" fill="hsl(${hue},55%,62%)"/>`).join('')).join('') +
      '<rect x="92" y="114" width="16" height="16" fill="hsl(' + hue + ',45%,45%)"/>',
    room: '<rect x="55" y="60" width="90" height="62" rx="4" fill="#fff" opacity=".95"/><rect x="66" y="88" width="50" height="22" rx="4" fill="hsl(' + hue + ',55%,62%)"/><rect x="66" y="80" width="14" height="14" rx="3" fill="hsl(' + hue + ',45%,48%)"/><rect x="120" y="70" width="16" height="22" rx="2" fill="hsl(' + hue + ',40%,80%)"/>',
    house: '<path d="M60 82 L100 50 L140 82 V130 H60 Z" fill="#fff" opacity=".95"/><rect x="90" y="102" width="20" height="28" fill="hsl(' + hue + ',45%,45%)"/><rect x="68" y="92" width="14" height="14" rx="1.5" fill="hsl(' + hue + ',55%,62%)"/><rect x="118" y="92" width="14" height="14" rx="1.5" fill="hsl(' + hue + ',55%,62%)"/>',
  }[p.kind] || '';
  const el = h('div', { class: `photo photo-${size}`, role: 'img', 'aria-label': 'Фотография объекта появится позже' });
  el.innerHTML = `<svg viewBox="0 0 200 150" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
    <defs><linearGradient id="g${p.id}${size}" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="hsl(${hue},70%,78%)"/><stop offset="1" stop-color="hsl(${(hue + 40) % 360},65%,60%)"/>
    </linearGradient></defs>
    <rect width="200" height="150" fill="url(#g${p.id}${size})"/>
    <circle cx="160" cy="34" r="14" fill="#fff" opacity=".35"/>
    <rect y="130" width="200" height="20" fill="#fff" opacity=".25"/>
    ${building}
  </svg>`;
  return el;
}

export function toast(message, type = 'ok') {
  const el = h('div', { class: `toast toast-${type}`, role: type === 'error' ? 'alert' : 'status' }, message);
  document.getElementById('toasts').append(el);
  setTimeout(() => el.classList.add('toast-hide'), 3500);
  setTimeout(() => el.remove(), 4000);
}

export function spinner(text = 'Загрузка…') {
  return h('div', { class: 'loading' }, h('span', { class: 'spinner', 'aria-hidden': 'true' }), text);
}

export function emptyState(title, text, action) {
  return h('div', { class: 'empty' }, h('div', { class: 'empty-icon', 'aria-hidden': 'true' }, '⌂'), h('h3', null, title), text && h('p', { class: 'muted' }, text), action);
}

export function errorBox(err) {
  return h('div', { class: 'alert alert-error', role: 'alert' }, err.message || String(err));
}

// Блокирует кнопку на время запроса, чтобы форму не отправили дважды.
export async function withBusy(button, fn) {
  const text = button.textContent;
  button.disabled = true;
  button.textContent = 'Подождите…';
  try {
    return await fn();
  } finally {
    button.disabled = false;
    button.textContent = text;
  }
}

export function field(label, control, hint) {
  return h('label', { class: 'field' }, h('span', { class: 'field-label' }, label), control, hint && h('span', { class: 'field-hint' }, hint));
}
