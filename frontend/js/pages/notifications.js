// Уведомления (ФТ-17). При открытии страницы все отмечаются прочитанными.

import { api } from '../api.js';
import { h, relativeDate, emptyState } from '../ui.js';

export async function notificationsPage() {
  const { items } = await api.get('/notifications');
  if (items.some((n) => !n.is_read)) {
    await api.post('/notifications/read');
    window.dispatchEvent(new Event('notifications-read'));
  }
  return h('div', { class: 'page narrow' },
    h('h1', null, 'Уведомления'),
    items.length
      ? h('ul', { class: 'notifications' }, items.map((n) => h('li', { class: n.is_read ? 'notification' : 'notification unread' },
        h('span', { class: 'dot', 'aria-hidden': 'true' }),
        h('div', null,
          n.link ? h('a', { href: `#${n.link}` }, n.text) : h('span', null, n.text),
          h('div', { class: 'muted small' }, relativeDate(n.created_at))))))
      : emptyState('Уведомлений нет', 'Здесь появятся новости о заявках, договорах, оплатах и ремонте.'),
  );
}
