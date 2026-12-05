// Карточка объекта (ФТ-5): галерея (ФТ-14), отзывы (ФТ-16) и форма заявки арендатора (ФТ-8).

import { api, session } from '../api.js';
import {
  h, photo, formatPrice, formatArea, formatDate, relativeDate, roomsLabel, KIND_LABELS,
  toast, withBusy, field, todayISO, plural, errorBox, rating, stars,
} from '../ui.js';
import { loadFavorites, favButton } from '../favorites.js';

const MONTHS = [1, 2, 3, 6, 11, 12, 24, 36];

export async function propertyPage({ params, navigate }) {
  const [p, reviews] = await Promise.all([
    api.get(`/properties/${params.id}`),
    api.get(`/properties/${params.id}/reviews`),
    loadFavorites(),
  ]);
  const user = session.user;

  const facts = [
    ['Тип жилья', KIND_LABELS[p.kind]],
    ['Комнат', p.rooms === 0 ? 'студия' : p.rooms],
    ['Общая площадь', formatArea(p.area_m2)],
    ['Этаж', p.floor ?? '—'],
    ['Цена за м²', formatPrice(Math.round(p.price_month / p.area_m2))],
    ['Опубликовано', relativeDate(p.created_at)],
  ];

  return h('div', { class: 'page' },
    h('nav', { class: 'breadcrumbs', 'aria-label': 'Навигация' },
      h('a', { href: '#/' }, 'Аренда'), ' › ',
      h('a', { href: `#/?city=${encodeURIComponent(p.city)}` }, p.city), ' › ',
      h('span', null, roomsLabel(p))),
    !p.is_active && h('div', { class: 'alert alert-warn' }, 'Объявление снято с публикации: объект уже сдан или арендодатель его скрыл.'),
    h('div', { class: 'property-layout' },
      h('div', { class: 'property-main' },
        h('div', { class: 'title-row' },
          h('div', null,
            h('h1', { class: 'property-title' }, p.title),
            h('div', { class: 'property-address' }, `${p.city}, ${p.address}`),
            h('div', { class: 'property-rating' }, rating(p))),
          favButton(p, { large: true })),
        gallery(p),
        h('section', { class: 'panel' },
          h('h2', null, 'О жилье'),
          h('dl', { class: 'facts' }, facts.map(([k, v]) => h('div', null, h('dt', null, k), h('dd', null, v))))),
        h('section', { class: 'panel' },
          h('h2', null, 'Описание'),
          h('p', { class: 'description' }, p.description || 'Арендодатель не добавил описание.')),
        reviewsSection(p, reviews)),
      h('aside', { class: 'property-side' },
        h('div', { class: 'panel sticky' },
          h('div', { class: 'side-price' }, formatPrice(p.price_month), h('span', null, ' в месяц')),
          h('div', { class: 'owner' },
            h('span', { class: 'avatar', 'aria-hidden': 'true' }, p.owner_name.charAt(0)),
            h('div', null, h('div', null, p.owner_name), h('small', { class: 'muted' }, 'Собственник'))),
          sidePanel(p, user, navigate)))),
  );
}

// Галерея: большое фото и миниатюры, переключение по клику и стрелками.
function gallery(p) {
  if (!p.photos?.length) return photo(p, 'large');
  let index = 0;
  const main = h('img', { src: p.photos[0].url, alt: `${p.title} — фото 1`, class: 'gallery-main' });
  const counter = h('span', { class: 'gallery-counter' });
  const thumbs = p.photos.map((ph, i) => h('button', {
    type: 'button', class: 'thumb', 'aria-label': `Фото ${i + 1}`, onClick: () => show(i),
  }, h('img', { src: ph.url, alt: '', loading: 'lazy' })));
  const show = (i) => {
    index = (i + p.photos.length) % p.photos.length;
    main.src = p.photos[index].url;
    main.alt = `${p.title} — фото ${index + 1}`;
    counter.textContent = `${index + 1} / ${p.photos.length}`;
    thumbs.forEach((t, j) => t.classList.toggle('active', j === index));
  };
  show(0);
  const nav = (d, label, text) => h('button', { type: 'button', class: `gallery-nav gallery-${label}`, 'aria-label': label === 'prev' ? 'Предыдущее фото' : 'Следующее фото', onClick: () => show(index + d) }, text);
  return h('div', { class: 'gallery', tabindex: '0', onKeydown: (e) => { if (e.key === 'ArrowLeft') show(index - 1); if (e.key === 'ArrowRight') show(index + 1); } },
    h('div', { class: 'gallery-stage' }, main, p.photos.length > 1 && [nav(-1, 'prev', '‹'), nav(1, 'next', '›')], counter),
    p.photos.length > 1 && h('div', { class: 'thumbs' }, thumbs));
}

function reviewsSection(p, reviews) {
  return h('section', { class: 'panel' },
    h('div', { class: 'section-head' },
      h('h2', null, 'Отзывы арендаторов'),
      rating(p)),
    reviews.length
      ? h('div', { class: 'reviews' }, reviews.map((r) => h('article', { class: 'review' },
        h('div', { class: 'review-head' },
          h('span', { class: 'avatar', 'aria-hidden': 'true' }, r.author_name.charAt(0)),
          h('div', null, h('strong', null, r.author_name), h('div', { class: 'muted small' }, formatDate(r.created_at))),
          h('span', { class: 'stars', title: `${r.rating} из 5` }, stars(r.rating))),
        r.text && h('p', null, r.text))))
      : h('p', { class: 'muted' }, 'Отзывы оставляют арендаторы, которые снимали этот объект через Квартал.'));
}

function sidePanel(p, user, navigate) {
  if (user?.role === 'admin') {
    return h('div', { class: 'stack' },
      h('p', { class: 'muted' }, 'Вы вошли как администратор.'),
      p.is_active && h('button', {
        class: 'btn btn-outline btn-block',
        onClick: async (e) => {
          if (!window.confirm('Снять объявление с публикации? Владелец получит уведомление.')) return;
          await withBusy(e.target, async () => {
            await api.del(`/admin/properties/${p.id}`);
            toast('Объявление снято модератором');
            navigate(`/property/${p.id}`);
          });
        },
      }, 'Снять с публикации (модерация)'));
  }
  if (user && user.id === p.owner_id) {
    return h('div', { class: 'stack' },
      h('p', { class: 'muted' }, 'Это ваше объявление.'),
      h('a', { href: `#/properties/${p.id}/edit`, class: 'btn btn-primary btn-block' }, 'Редактировать и фото'),
      h('a', { href: '#/landlord?tab=applications', class: 'btn btn-outline btn-block' }, 'Заявки на мои объекты'));
  }
  if (!p.is_active) return h('p', { class: 'muted' }, 'Заявки на этот объект больше не принимаются.');
  if (!user) {
    return h('div', { class: 'stack' },
      h('p', null, 'Чтобы подать заявку арендодателю, войдите как арендатор.'),
      h('a', { href: `#/login?next=${encodeURIComponent(`/property/${p.id}`)}`, class: 'btn btn-primary btn-block' }, 'Войти'),
      h('a', { href: '#/register?role=tenant', class: 'btn btn-outline btn-block' }, 'Зарегистрироваться'));
  }
  if (user.role !== 'tenant') return h('p', { class: 'muted' }, 'Заявки подают арендаторы. Вы вошли как арендодатель.');
  return applicationForm(p, navigate);
}

function applicationForm(p, navigate) {
  const start = h('input', { type: 'date', name: 'desired_start', required: true, min: todayISO(), max: todayISO(365), value: todayISO(7) });
  const months = h('select', { name: 'months' }, MONTHS.map((m) => h('option', { value: m, selected: m === 11 }, `${m} ${plural(m, ['месяц', 'месяца', 'месяцев'])}`)));
  const message = h('textarea', { name: 'message', rows: 4, maxlength: 1000, placeholder: 'Расскажите о себе: сколько человек будет жить, есть ли животные, когда удобно посмотреть квартиру.' });
  const summary = h('div', { class: 'summary' });
  const errors = h('div');

  const updateSummary = () => {
    if (!start.value) return summary.replaceChildren();
    const n = Number(months.value);
    summary.replaceChildren(
      h('div', null, 'Срок: ', h('strong', null, `${formatDate(start.value)} — ${formatDate(leaseEnd(start.value, n))}`)),
      h('div', null, `${n} ${plural(n, ['платёж', 'платежа', 'платежей'])} по ${formatPrice(p.price_month)}`),
    );
  };
  start.addEventListener('input', updateSummary);
  months.addEventListener('change', updateSummary);
  updateSummary();

  const submit = h('button', { type: 'submit', class: 'btn btn-primary btn-block btn-lg' }, 'Отправить заявку');
  return h('form', {
    class: 'stack',
    onSubmit: (e) => {
      e.preventDefault();
      withBusy(submit, async () => {
        try {
          await api.post(`/properties/${p.id}/applications`, { desired_start: start.value, months: Number(months.value), message: message.value });
          toast('Заявка отправлена арендодателю');
          navigate('/applications');
        } catch (err) {
          errors.replaceChildren(errorBox(err));
        }
      });
    },
  },
    h('h3', null, 'Заявка на аренду'),
    field('Дата заезда', start),
    field('Срок аренды', months),
    field('Сообщение арендодателю', message),
    summary, errors, submit);
}

// Та же логика, что на сервере: дата окончания — день перед датой следующего «ежемесячного» дня.
function leaseEnd(startISO, months) {
  const [y, m, d] = startISO.split('-').map(Number);
  const lastDay = new Date(y, m - 1 + months + 1, 0).getDate();
  const end = new Date(y, m - 1 + months, Math.min(d, lastDay));
  end.setDate(end.getDate() - 1);
  return `${end.getFullYear()}-${String(end.getMonth() + 1).padStart(2, '0')}-${String(end.getDate()).padStart(2, '0')}`;
}
