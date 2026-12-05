// Кабинет арендодателя: объявления и поступившие заявки (ФТ-6, ФТ-7, ФТ-9, ФТ-10).

import { api } from '../api.js';
import { h, photo, badge, formatPrice, factsLine, plural, emptyState, toast } from '../ui.js';
import { applicationCard } from './applications.js';

export async function landlordPage({ query, refresh }) {
  const tab = query.get('tab') === 'applications' ? 'applications' : 'objects';
  const [props, apps, leases] = await Promise.all([api.get('/my/properties'), api.get('/applications'), api.get('/leases')]);

  const active = props.filter((p) => p.is_active).length;
  const pending = apps.filter((a) => a.status === 'pending').length;
  const activeLeases = leases.filter((l) => l.status === 'active');
  const income = activeLeases.reduce((sum, l) => sum + l.price_month, 0);

  const tabs = h('div', { class: 'tabs', role: 'tablist' },
    h('a', { href: '#/landlord', class: tab === 'objects' ? 'tab active' : 'tab', role: 'tab' }, `Объявления · ${props.length}`),
    h('a', { href: '#/landlord?tab=applications', class: tab === 'applications' ? 'tab active' : 'tab', role: 'tab' },
      'Заявки', pending > 0 && h('span', { class: 'count' }, pending)));

  const body = tab === 'objects'
    ? objectsList(props, refresh)
    : applicationsList(apps, refresh);

  return h('div', { class: 'page' },
    h('div', { class: 'page-head' },
      h('h1', null, 'Кабинет арендодателя'),
      h('a', { href: '#/properties/new', class: 'btn btn-primary' }, '+ Разместить объявление')),
    h('div', { class: 'stats' },
      stat('Опубликовано', active, `из ${props.length}`),
      stat('Новые заявки', pending, pending ? 'ждут решения' : 'всё рассмотрено'),
      stat('Действующие договоры', activeLeases.length, h('a', { href: '#/leases' }, 'открыть')),
      stat('Доход в месяц', formatPrice(income), 'по действующим договорам')),
    tabs, body);
}

function stat(label, value, note) {
  return h('div', { class: 'stat' }, h('span', { class: 'muted small' }, label), h('strong', null, value), h('span', { class: 'muted small' }, note));
}

function objectsList(props, refresh) {
  if (!props.length) {
    return emptyState('У вас пока нет объявлений', 'Разместите первый объект — он сразу появится в поиске.',
      h('a', { href: '#/properties/new', class: 'btn btn-primary' }, 'Разместить объявление'));
  }
  return h('div', { class: 'stack' }, props.map((p) => h('article', { class: 'my-object' },
    h('a', { href: `#/property/${p.id}`, class: 'my-object-photo', tabindex: '-1', 'aria-hidden': 'true' }, photo(p, 'thumb')),
    h('div', { class: 'my-object-body' },
      h('a', { href: `#/property/${p.id}`, class: 'listing-title' }, p.title),
      h('div', { class: 'muted small' }, `${factsLine(p)} · ${p.city}, ${p.address}`),
      h('div', { class: 'my-object-badges' },
        h('span', { class: p.is_active ? 'badge badge-ok' : 'badge badge-muted' }, p.is_active ? 'Опубликовано' : 'Снято с публикации'),
        p.pending_applications > 0 && h('a', { href: '#/landlord?tab=applications', class: 'badge badge-warn' },
          `${p.pending_applications} ${plural(p.pending_applications, ['новая заявка', 'новые заявки', 'новых заявок'])}`))),
    h('div', { class: 'my-object-side' },
      h('strong', null, formatPrice(p.price_month)),
      h('div', { class: 'actions' },
        h('a', { href: `#/properties/${p.id}/edit`, class: 'btn btn-outline btn-sm' }, 'Изменить'),
        h('button', { class: 'btn btn-ghost btn-sm', onClick: (e) => togglePublished(e.target, p, refresh) },
          p.is_active ? 'Снять' : 'Опубликовать'))))));
}

async function togglePublished(button, p, refresh) {
  button.disabled = true;
  try {
    if (p.is_active) {
      await api.del(`/properties/${p.id}`);
      toast('Объявление снято с публикации');
    } else {
      const { title, description, kind, city, address, rooms, area_m2, floor, price_month } = p;
      await api.put(`/properties/${p.id}`, { title, description, kind, city, address, rooms, area_m2, floor, price_month, is_active: true });
      toast('Объявление снова в поиске');
    }
    refresh();
  } catch (err) {
    toast(err.message, 'error');
    button.disabled = false;
  }
}

function applicationsList(apps, refresh) {
  if (!apps.length) {
    return emptyState('Заявок пока нет', 'Когда арендаторы откликнутся на ваши объявления, заявки появятся здесь.');
  }
  return h('div', { class: 'stack-lg' }, apps.map((a) => applicationCard(a, { forLandlord: true, onChange: refresh })));
}
