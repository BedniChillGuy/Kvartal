// Точка входа фронтенда: шапка сайта и маршрутизация по адресу после # (hash-router).

import { api, session } from './api.js';
import { h, spinner, errorBox } from './ui.js';
import { catalogPage } from './pages/catalog.js';
import { propertyPage } from './pages/property.js';
import { loginPage, registerPage } from './pages/auth.js';
import { propertyFormPage } from './pages/property-form.js';
import { landlordPage } from './pages/landlord.js';
import { applicationsPage } from './pages/applications.js';
import { leasesPage } from './pages/leases.js';
import { maintenancePage } from './pages/maintenance.js';
import { notificationsPage } from './pages/notifications.js';
import { favoritesPage } from './pages/favorites.js';
import { adminPage } from './pages/admin.js';

// Маршрут → страница. role: кому доступна страница (null — всем).
const routes = [
  { path: '/', page: catalogPage },
  { path: '/property/:id', page: propertyPage },
  { path: '/login', page: loginPage },
  { path: '/register', page: registerPage },
  { path: '/landlord', page: landlordPage, role: 'landlord' },
  { path: '/properties/new', page: propertyFormPage, role: 'landlord' },
  { path: '/properties/:id/edit', page: propertyFormPage, role: 'landlord' },
  { path: '/applications', page: applicationsPage, role: 'tenant' },
  { path: '/leases', page: leasesPage, role: 'any' },
  { path: '/maintenance', page: maintenancePage, role: 'any' },
  { path: '/notifications', page: notificationsPage, role: 'any' },
  { path: '/favorites', page: favoritesPage, role: 'any' },
  { path: '/admin', page: adminPage, role: 'admin' },
];

export function navigate(path) {
  if (location.hash === `#${path}`) render();
  else location.hash = path;
}

function parseLocation() {
  const raw = location.hash.slice(1) || '/';
  const [path, qs] = raw.split('?');
  return { path, query: new URLSearchParams(qs || '') };
}

function match(path) {
  const parts = path.split('/').filter(Boolean);
  for (const route of routes) {
    const pattern = route.path.split('/').filter(Boolean);
    if (pattern.length !== parts.length) continue;
    const params = {};
    const ok = pattern.every((seg, i) => {
      if (seg.startsWith(':')) {
        params[seg.slice(1)] = decodeURIComponent(parts[i]);
        return true;
      }
      return seg === parts[i];
    });
    if (ok) return { route, params };
  }
  return null;
}

const main = document.getElementById('app');
let renderId = 0;

async function render() {
  const id = ++renderId;
  const { path, query } = parseLocation();
  const found = match(path);
  closeMenu();
  updateNav(path);

  if (!found) {
    main.replaceChildren(h('div', { class: 'empty' }, h('h1', null, 'Страница не найдена'), h('a', { href: '#/', class: 'btn btn-primary' }, 'На главную')));
    return;
  }
  const { route, params } = found;
  const user = session.user;
  if (route.role && !user) {
    navigate(`/login?next=${encodeURIComponent(path)}`);
    return;
  }
  if (route.role && route.role !== 'any' && user.role !== route.role) {
    main.replaceChildren(h('div', { class: 'empty' }, h('h1', null, 'Раздел недоступен'),
      h('p', { class: 'muted' }, { landlord: 'Этот раздел — для арендодателей.', tenant: 'Этот раздел — для арендаторов.', admin: 'Этот раздел — для администратора.' }[route.role]),
      h('a', { href: '#/', class: 'btn btn-primary' }, 'К поиску жилья')));
    return;
  }

  main.replaceChildren(spinner());
  try {
    const node = await route.page({ params, query, navigate, refresh: render });
    if (id !== renderId) return; // пользователь уже ушёл на другую страницу
    main.replaceChildren(node);
  } catch (err) {
    if (id !== renderId) return;
    main.replaceChildren(errorBox(err));
  }
  if (!query.has('keepScroll')) window.scrollTo(0, 0);
}

// ---------- Шапка ----------

const nav = document.getElementById('nav');
const toggle = document.getElementById('nav-toggle');

function link(href, text, current) {
  return h('a', { href: `#${href}`, class: current === href ? 'nav-link active' : 'nav-link' }, text);
}

function updateNav(current) {
  const user = session.user;
  const items = [link('/', 'Снять жильё', current)];
  if (user?.role === 'landlord') {
    items.push(link('/landlord', 'Мои объявления', current), link('/leases', 'Договоры', current), link('/maintenance', 'Ремонт', current));
  } else if (user?.role === 'tenant') {
    items.push(link('/favorites', 'Избранное', current), link('/applications', 'Заявки', current), link('/leases', 'Договоры', current), link('/maintenance', 'Ремонт', current));
  } else if (user?.role === 'admin') {
    items.push(link('/admin', 'Панель администратора', current));
  }
  const right = user
    ? [
        user.role === 'landlord' && h('a', { href: '#/properties/new', class: 'btn btn-primary btn-sm' }, '+ Объявление'),
        bell,
        h('span', { class: 'nav-user', title: user.email },
          h('span', { class: 'avatar', 'aria-hidden': 'true' }, user.full_name.trim().charAt(0).toUpperCase()),
          h('span', { class: 'nav-user-text' }, h('span', null, user.full_name), h('small', null, { landlord: 'Арендодатель', tenant: 'Арендатор', admin: 'Администратор' }[user.role]))),
        h('button', { class: 'btn btn-ghost btn-sm', onClick: () => { session.clear(); navigate('/'); } }, 'Выйти'),
      ]
    : [
        h('a', { href: '#/register?role=landlord', class: 'nav-link' }, 'Сдать жильё'),
        h('a', { href: '#/login', class: 'btn btn-ghost btn-sm' }, 'Войти'),
        h('a', { href: '#/register', class: 'btn btn-primary btn-sm' }, 'Регистрация'),
      ];
  nav.replaceChildren(h('div', { class: 'nav-main' }, items), h('div', { class: 'nav-side' }, right));
}

function closeMenu() {
  nav.classList.remove('open');
  toggle.setAttribute('aria-expanded', 'false');
}

toggle.addEventListener('click', () => {
  const open = nav.classList.toggle('open');
  toggle.setAttribute('aria-expanded', String(open));
});

// ---------- Колокольчик уведомлений (ФТ-17) ----------

const bellCount = h('span', { class: 'bell-count', hidden: true });
const bell = h('a', { href: '#/notifications', class: 'bell', 'aria-label': 'Уведомления' }, '🔔', bellCount);

async function refreshBell() {
  if (!session.user) return;
  try {
    const { unread } = await api.get('/notifications');
    bellCount.textContent = unread > 99 ? '99+' : String(unread);
    bellCount.hidden = unread === 0;
    bell.setAttribute('aria-label', unread ? `Уведомления: ${unread} новых` : 'Уведомления');
  } catch { /* сеть недоступна — попробуем позже */ }
}

setInterval(refreshBell, 30000);
window.addEventListener('notifications-read', () => { bellCount.hidden = true; });
window.addEventListener('hashchange', refreshBell);
window.addEventListener('session-change', refreshBell);
refreshBell();

window.addEventListener('hashchange', render);
window.addEventListener('session-change', () => updateNav(parseLocation().path));
render();
