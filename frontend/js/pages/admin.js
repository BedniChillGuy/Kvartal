// Панель администратора (ФТ-18): сводка, пользователи и блокировка.

import { api } from '../api.js';
import { h, formatPrice, formatDate, toast } from '../ui.js';

const ROLES = { tenant: 'Арендатор', landlord: 'Арендодатель', admin: 'Администратор' };

export async function adminPage({ query, refresh }) {
  const [stats, users] = await Promise.all([api.get('/admin/stats'), api.get('/admin/users')]);
  const filter = query.get('role') || '';
  const shown = filter ? users.filter((u) => u.role === filter) : users;

  const tile = (label, value, note) => h('div', { class: 'stat' }, h('span', { class: 'muted small' }, label), h('strong', null, value), note && h('span', { class: 'muted small' }, note));

  return h('div', { class: 'page' },
    h('h1', null, 'Панель администратора'),
    h('div', { class: 'stats stats-6' },
      tile('Пользователи', stats.tenants + stats.landlords, `${stats.tenants} арендаторов · ${stats.landlords} арендодателей`),
      tile('Объявления', stats.properties_active, `активных из ${stats.properties_total} · ${stats.photos_total} фото`),
      tile('Заявки', stats.applications_open, `ждут решения из ${stats.applications_total}`),
      tile('Договоры', stats.leases_active, 'действуют сейчас'),
      tile('Оплачено в этом месяце', formatPrice(stats.paid_this_month), `просроченных платежей: ${stats.payments_overdue}`),
      tile('Ремонт и отзывы', stats.maintenance_open, `открытых заявок · ${stats.reviews_total} отзывов`)),
    h('div', { class: 'section-head' },
      h('h2', null, 'Пользователи'),
      h('div', { class: 'tabs tabs-inline' },
        [['', 'Все'], ['tenant', 'Арендаторы'], ['landlord', 'Арендодатели']].map(([role, text]) =>
          h('a', { href: role ? `#/admin?role=${role}` : '#/admin', class: role === filter ? 'tab active' : 'tab' }, text)))),
    h('div', { class: 'table-wrap panel' },
      h('table', { class: 'table' },
        h('thead', null, h('tr', null, ['Пользователь', 'Роль', 'Телефон', 'Объекты', 'Договоры', 'С нами с', ''].map((t) => h('th', null, t)))),
        h('tbody', null, shown.map((u) => h('tr', { class: u.is_blocked ? 'blocked' : null },
          h('td', null, h('div', null, u.full_name), h('div', { class: 'muted small' }, u.email)),
          h('td', null, ROLES[u.role]),
          h('td', null, u.phone),
          h('td', { class: 'num' }, u.properties),
          h('td', { class: 'num' }, u.leases),
          h('td', null, formatDate(u.created_at)),
          h('td', null, u.role !== 'admin' && h('button', {
            class: u.is_blocked ? 'btn btn-outline btn-xs' : 'btn btn-ghost btn-xs',
            onClick: async (e) => {
              e.target.disabled = true;
              try {
                await api.post(`/admin/users/${u.id}/block`, { blocked: !u.is_blocked });
                toast(u.is_blocked ? 'Пользователь разблокирован' : 'Пользователь заблокирован: войти он не сможет');
                refresh();
              } catch (err) {
                toast(err.message, 'error');
                e.target.disabled = false;
              }
            },
          }, u.is_blocked ? 'Разблокировать' : 'Заблокировать')))))),
    ),
  );
}
