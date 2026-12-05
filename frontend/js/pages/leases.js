// Договоры и график платежей (ФТ-12) с отметкой об оплате (ФТ-13).

import { api, session } from '../api.js';
import { h, badge, formatDate, formatPrice, plural, emptyState, toast, spinner, errorBox, field, withBusy, parseDate } from '../ui.js';

export async function leasesPage() {
  const leases = await api.get('/leases');
  const isTenant = session.user.role === 'tenant';
  return h('div', { class: 'page' },
    h('div', { class: 'page-head' },
      h('div', null,
        h('h1', null, 'Договоры аренды'),
        h('p', { class: 'muted' }, isTenant ? 'Условия договоров и график оплаты.' : 'Договоры по вашим объектам и поступление оплаты.'))),
    leases.length
      ? h('div', { class: 'stack-lg' }, leases.map((l) => leaseCard(l, isTenant)))
      : emptyState('Договоров пока нет', isTenant
        ? 'Договор появится, когда арендодатель одобрит вашу заявку.'
        : 'Договор создаётся автоматически, когда вы одобряете заявку.'),
  );
}

function leaseCard(l, isTenant) {
  const progressFill = h('div', { class: 'progress-fill' });
  const progressText = h('span', { class: 'small' });
  const nextDue = h('span', { class: 'small' });
  const state = { paid: l.payments_paid };

  const updateProgress = (nextDueDate) => {
    progressFill.style.width = `${(state.paid / l.payments_total) * 100}%`;
    progressText.textContent = `Оплачено ${state.paid} из ${l.payments_total}`;
    nextDue.textContent = nextDueDate ? `Следующий платёж — ${formatDate(nextDueDate)}` : 'Все платежи внесены';
  };
  updateProgress(l.next_due_date);

  const scheduleBox = h('div', { class: 'schedule', hidden: true });
  const extra = h('div');
  let loaded = false;
  const toggle = h('button', {
    class: 'btn btn-outline btn-sm',
    'aria-expanded': 'false',
    onClick: async () => {
      const open = scheduleBox.hidden;
      scheduleBox.hidden = !open;
      toggle.setAttribute('aria-expanded', String(open));
      toggle.textContent = open ? 'Скрыть график' : 'График платежей';
      if (open && !loaded) {
        loaded = true;
        scheduleBox.replaceChildren(spinner());
        try {
          const payments = await api.get(`/leases/${l.id}/payments`);
          scheduleBox.replaceChildren(scheduleTable(payments, isTenant, (rest) => {
            state.paid += 1;
            updateProgress(rest.find((p) => !p.paid_at)?.due_date);
          }));
        } catch (err) {
          loaded = false;
          scheduleBox.replaceChildren(errorBox(err));
        }
      }
    },
  }, 'График платежей');

  const other = isTenant
    ? ['Арендодатель', l.landlord_name, l.landlord_phone]
    : ['Арендатор', l.tenant_name, l.tenant_phone];

  return h('article', { class: 'lease-card' },
    h('div', { class: 'app-head' },
      h('div', null,
        h('span', { class: 'muted small' }, `Договор № ${l.id}`),
        h('a', { href: `#/property/${l.property_id}`, class: 'app-title' }, l.property_title)),
      h('div', { class: 'badges' },
        l.overdue_count > 0 && h('span', { class: 'badge badge-danger' }, `Просрочено: ${l.overdue_count}`),
        badge(l.status))),
    h('div', { class: 'muted small' }, `${l.property_city}, ${l.property_address}`),
    h('div', { class: 'app-grid' },
      h('div', null, h('span', { class: 'muted small' }, 'Срок'), h('div', null, `${formatDate(l.start_date)} — ${formatDate(l.end_date)}`)),
      h('div', null, h('span', { class: 'muted small' }, 'Плата'), h('div', null, `${formatPrice(l.price_month)}/мес`)),
      h('div', null, h('span', { class: 'muted small' }, other[0]), h('div', null, other[1]),
        h('a', { href: `tel:${other[2].replace(/[^\d+]/g, '')}`, class: 'small' }, other[2]))),
    h('div', { class: 'progress-row' },
      h('div', { class: 'progress', role: 'progressbar', 'aria-valuemin': 0, 'aria-valuemax': l.payments_total, 'aria-valuenow': l.payments_paid }, progressFill),
      h('div', { class: 'progress-labels' }, progressText, nextDue)),
    h('div', { class: 'app-foot' }, tenantActions(l, isTenant, extra), toggle),
    extra,
    scheduleBox,
  );
}

function scheduleTable(payments, isTenant, onPaid) {
  const rows = payments.map((p, i) => {
    const status = h('td');
    const renderStatus = () => {
      if (p.paid_at) {
        status.replaceChildren(h('span', { class: 'badge badge-ok' }, `Оплачен ${formatDate(p.paid_at)}`));
      } else if (isTenant) {
        status.replaceChildren(h('span', { class: 'pay-cell' },
          p.overdue && h('span', { class: 'badge badge-danger' }, 'Просрочен'),
          h('button', { class: 'btn btn-primary btn-xs', onClick: (e) => pay(e.target, p) }, 'Отметить оплату')));
      } else {
        status.replaceChildren(h('span', { class: p.overdue ? 'badge badge-danger' : 'badge badge-muted' }, p.overdue ? 'Просрочен' : 'Ожидается'));
      }
    };
    const pay = async (button, payment) => {
      button.disabled = true;
      try {
        const updated = await api.post(`/payments/${payment.id}/pay`);
        Object.assign(payment, updated);
        row.classList.remove('overdue');
        renderStatus();
        toast(`Платёж за ${formatDate(payment.due_date)} отмечен`);
        onPaid(payments);
      } catch (err) {
        toast(err.message, 'error');
        button.disabled = false;
      }
    };
    renderStatus();
    const row = h('tr', { class: p.overdue ? 'overdue' : null },
      h('td', null, i + 1), h('td', null, formatDate(p.due_date)), h('td', { class: 'num' }, formatPrice(p.amount)), status);
    return row;
  });
  const total = payments.reduce((s, p) => s + p.amount, 0);
  return h('div', { class: 'table-wrap' },
    h('table', { class: 'table' },
      h('thead', null, h('tr', null, h('th', null, '№'), h('th', null, 'Срок оплаты'), h('th', { class: 'num' }, 'Сумма'), h('th', null, 'Статус'))),
      h('tbody', null, rows),
      h('tfoot', null, h('tr', null, h('td'), h('td', null, `Итого за ${payments.length} ${plural(payments.length, ['месяц', 'месяца', 'месяцев'])}`), h('td', { class: 'num' }, formatPrice(total)), h('td')))));
}

// Действия арендатора по договору: заявка на ремонт (ФТ-15) и отзыв (ФТ-16).
function tenantActions(l, isTenant, extra) {
  if (!isTenant) return h('span');
  const started = parseDate(l.start_date) <= new Date();
  const actions = h('div', { class: 'actions actions-left' });
  if (l.status === 'active') {
    actions.append(h('button', { class: 'btn btn-ghost btn-sm', onClick: () => extra.replaceChildren(maintenanceForm(l, extra)) }, '🔧 Сообщить о поломке'));
  }
  if (started && !l.review_id) {
    actions.append(h('button', { class: 'btn btn-ghost btn-sm', onClick: () => extra.replaceChildren(reviewForm(l, extra, actions)) }, '★ Оставить отзыв'));
  }
  return actions;
}

function maintenanceForm(l, box) {
  const title = h('input', { name: 'title', required: true, minlength: 3, maxlength: 120, placeholder: 'Например: течёт кран на кухне' });
  const description = h('textarea', { name: 'description', rows: 3, maxlength: 2000, placeholder: 'Когда началось, что уже пробовали сделать' });
  const errors = h('div');
  const submit = h('button', { type: 'submit', class: 'btn btn-primary btn-sm' }, 'Отправить арендодателю');
  return h('form', {
    class: 'inline-form stack',
    onSubmit: (e) => {
      e.preventDefault();
      withBusy(submit, async () => {
        try {
          await api.post(`/leases/${l.id}/maintenance`, { title: title.value, description: description.value });
          toast('Заявка на ремонт отправлена');
          box.replaceChildren(h('div', { class: 'alert alert-ok' }, 'Заявка отправлена. Статус — в разделе ', h('a', { href: '#/maintenance' }, '«Ремонт»'), '.'));
        } catch (err) {
          errors.replaceChildren(errorBox(err));
        }
      });
    },
  }, h('h3', null, 'Заявка на ремонт'), field('Что случилось', title), field('Подробности', description), errors,
  h('div', { class: 'actions actions-left' }, submit, h('button', { type: 'button', class: 'btn btn-ghost btn-sm', onClick: () => box.replaceChildren() }, 'Отмена')));
}

function reviewForm(l, box, actions) {
  let value = 5;
  const starButtons = [1, 2, 3, 4, 5].map((n) => h('button', {
    type: 'button', class: 'star-btn', 'aria-label': `${n} из 5`,
    onClick: () => { value = n; paint(); },
  }, '★'));
  const paint = () => starButtons.forEach((b, i) => b.classList.toggle('on', i < value));
  paint();
  const text = h('textarea', { rows: 3, maxlength: 2000, placeholder: 'Что понравилось, что стоит учесть следующим арендаторам' });
  const errors = h('div');
  const submit = h('button', { type: 'submit', class: 'btn btn-primary btn-sm' }, 'Опубликовать отзыв');
  return h('form', {
    class: 'inline-form stack',
    onSubmit: (e) => {
      e.preventDefault();
      withBusy(submit, async () => {
        try {
          await api.post(`/leases/${l.id}/review`, { rating: value, text: text.value });
          toast('Спасибо за отзыв!');
          [...actions.children].find((b) => b.textContent.includes('отзыв'))?.remove();
          box.replaceChildren(h('div', { class: 'alert alert-ok' }, 'Отзыв опубликован на ', h('a', { href: `#/property/${l.property_id}` }, 'странице объекта'), '.'));
        } catch (err) {
          errors.replaceChildren(errorBox(err));
        }
      });
    },
  }, h('h3', null, 'Отзыв об объекте'), h('div', { class: 'star-input', role: 'group', 'aria-label': 'Оценка' }, starButtons),
  field('Отзыв', text), errors,
  h('div', { class: 'actions actions-left' }, submit, h('button', { type: 'button', class: 'btn btn-ghost btn-sm', onClick: () => box.replaceChildren() }, 'Отмена')));
}