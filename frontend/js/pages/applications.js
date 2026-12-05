// Заявки: карточка заявки (общая для обеих ролей) и страница «Мои заявки» арендатора (ФТ-9).

import { api } from '../api.js';
import { h, badge, formatDate, formatPrice, relativeDate, plural, emptyState, toast } from '../ui.js';

// Карточка заявки. forLandlord — показать контакты арендатора и кнопки решения (ФТ-10).
export function applicationCard(a, { forLandlord = false, onChange } = {}) {
  const actions = [];
  if (forLandlord && a.status === 'pending') {
    actions.push(
      h('button', {
        class: 'btn btn-primary btn-sm',
        onClick: (e) => decide(e.target, a, 'approve', onChange),
      }, 'Одобрить'),
      h('button', {
        class: 'btn btn-ghost btn-sm',
        onClick: (e) => decide(e.target, a, 'reject', onChange),
      }, 'Отклонить'),
    );
  }
  if (a.status === 'approved') {
    actions.push(h('a', { href: '#/leases', class: 'btn btn-outline btn-sm' }, `Договор № ${a.lease_id}`));
  }

  return h('article', { class: `app-card status-${a.status}` },
    h('div', { class: 'app-head' },
      h('a', { href: `#/property/${a.property_id}`, class: 'app-title' }, a.property_title),
      badge(a.status)),
    h('div', { class: 'muted small' }, `${a.property_city}, ${a.property_address}`),
    h('div', { class: 'app-grid' },
      forLandlord && h('div', null, h('span', { class: 'muted small' }, 'Арендатор'),
        h('div', null, a.tenant_name),
        h('a', { href: `tel:${a.tenant_phone.replace(/[^\d+]/g, '')}`, class: 'small' }, a.tenant_phone)),
      h('div', null, h('span', { class: 'muted small' }, 'Заезд'), h('div', null, formatDate(a.desired_start))),
      h('div', null, h('span', { class: 'muted small' }, 'Срок'), h('div', null, `${a.months} ${plural(a.months, ['месяц', 'месяца', 'месяцев'])}`)),
      h('div', null, h('span', { class: 'muted small' }, 'Цена'), h('div', null, `${formatPrice(a.price_month)}/мес`))),
    a.message && h('blockquote', { class: 'app-message' }, a.message),
    h('div', { class: 'app-foot' },
      h('span', { class: 'muted small' }, `Подана ${relativeDate(a.created_at)}`),
      h('div', { class: 'actions' }, actions)),
  );
}

async function decide(button, a, action, onChange) {
  const question = action === 'approve'
    ? `Одобрить заявку от ${a.tenant_name}?\n\nБудет создан договор и график из ${a.months} ${plural(a.months, ['платежа', 'платежей', 'платежей'])}. Объявление снимется с публикации, остальные заявки на объект будут отклонены.`
    : `Отклонить заявку от ${a.tenant_name}?`;
  if (!window.confirm(question)) return;
  button.disabled = true;
  try {
    if (action === 'approve') {
      const res = await api.post(`/applications/${a.id}/approve`);
      toast(`Договор № ${res.lease_id} создан, график из ${res.payments} платежей готов`);
    } else {
      await api.post(`/applications/${a.id}/reject`);
      toast('Заявка отклонена');
    }
    onChange?.();
  } catch (err) {
    toast(err.message, 'error');
    button.disabled = false;
  }
}

export async function applicationsPage() {
  const apps = await api.get('/applications');
  const pending = apps.filter((a) => a.status === 'pending').length;
  return h('div', { class: 'page' },
    h('div', { class: 'page-head' },
      h('div', null,
        h('h1', null, 'Мои заявки'),
        h('p', { class: 'muted' }, pending ? `${pending} ${plural(pending, ['заявка ждёт', 'заявки ждут', 'заявок ждут'])} решения арендодателя` : 'Здесь появятся заявки, которые вы отправите арендодателям.')),
      h('a', { href: '#/', class: 'btn btn-primary' }, 'Найти жильё')),
    apps.length
      ? h('div', { class: 'stack-lg' }, apps.map((a) => applicationCard(a)))
      : emptyState('Заявок пока нет', 'Найдите подходящий объект и отправьте заявку арендодателю.', h('a', { href: '#/', class: 'btn btn-primary' }, 'Перейти к поиску')),
  );
}
