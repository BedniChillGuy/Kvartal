// Заявки на ремонт (ФТ-15): арендатор видит свои, арендодатель — по своим объектам и меняет статус.

import { api, session } from '../api.js';
import { h, badge, relativeDate, emptyState, toast } from '../ui.js';

const NEXT = { new: [['in_progress', 'Взять в работу'], ['done', 'Отметить выполненной']], in_progress: [['done', 'Отметить выполненной']] };

export async function maintenancePage({ refresh }) {
  const items = await api.get('/maintenance');
  const isLandlord = session.user.role === 'landlord';
  const open = items.filter((m) => m.status !== 'done').length;
  return h('div', { class: 'page' },
    h('div', { class: 'page-head' },
      h('div', null,
        h('h1', null, 'Заявки на ремонт'),
        h('p', { class: 'muted' }, isLandlord
          ? `Неисправности в ваших объектах. Открытых заявок: ${open}.`
          : 'Сообщить о поломке можно из карточки договора в разделе «Договоры».')),
      !isLandlord && h('a', { href: '#/leases', class: 'btn btn-primary' }, 'К договорам')),
    items.length
      ? h('div', { class: 'stack-lg' }, items.map((m) => card(m, isLandlord, refresh)))
      : emptyState('Заявок на ремонт нет', isLandlord ? 'Когда арендатор сообщит о поломке, заявка появится здесь.' : 'Если что-то сломается, сообщите арендодателю через договор.'),
  );
}

function card(m, isLandlord, refresh) {
  const buttons = isLandlord ? (NEXT[m.status] || []).map(([status, text], i) => h('button', {
    class: i === 0 ? 'btn btn-primary btn-sm' : 'btn btn-ghost btn-sm',
    onClick: async (e) => {
      e.target.disabled = true;
      try {
        await api.patch(`/maintenance/${m.id}`, { status });
        toast('Статус обновлён, арендатор получил уведомление');
        refresh();
      } catch (err) {
        toast(err.message, 'error');
        e.target.disabled = false;
      }
    },
  }, text)) : [];
  return h('article', { class: `app-card status-${m.status === 'done' ? 'approved' : 'pending'}` },
    h('div', { class: 'app-head' },
      h('div', null,
        h('span', { class: 'app-title' }, m.title),
        h('a', { href: `#/property/${m.property_id}`, class: 'small' }, `${m.property_title} · ${m.property_address}`)),
      badge(m.status)),
    m.description && h('blockquote', { class: 'app-message' }, m.description),
    h('div', { class: 'app-foot' },
      h('span', { class: 'muted small' },
        `Создана ${relativeDate(m.created_at)} · договор № ${m.lease_id}`,
        isLandlord && ` · ${m.tenant_name}, `, isLandlord && h('a', { href: `tel:${m.tenant_phone.replace(/[^\d+]/g, '')}` }, m.tenant_phone)),
      h('div', { class: 'actions' }, buttons)));
}
