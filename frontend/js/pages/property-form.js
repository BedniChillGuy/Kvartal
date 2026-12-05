// Форма размещения и редактирования объявления (ФТ-6, ФТ-7).

import { api, session } from '../api.js';
import { h, field, withBusy, errorBox, toast, KIND_LABELS } from '../ui.js';

export async function propertyFormPage({ params, query, navigate }) {
  const editing = Boolean(params.id);
  const [p, cities] = await Promise.all([
    editing ? api.get(`/properties/${params.id}`) : Promise.resolve(null),
    api.get('/cities'),
  ]);
  if (p && p.owner_id !== session.user.id) {
    return h('div', { class: 'empty' }, h('h1', null, 'Это чужое объявление'), h('a', { href: '#/landlord', class: 'btn btn-primary' }, 'К моим объявлениям'));
  }

  const v = p || { title: '', description: '', kind: 'apartment', city: '', address: '', rooms: 1, area_m2: '', floor: '', price_month: '' };
  const title = h('input', { name: 'title', required: true, minlength: 5, maxlength: 120, value: v.title, placeholder: 'Светлая двушка у метро' });
  const kind = h('select', { name: 'kind' }, Object.entries(KIND_LABELS).map(([value, text]) => h('option', { value, selected: value === v.kind }, text)));
  const rooms = h('select', { name: 'rooms' },
    [0, 1, 2, 3, 4, 5, 6, 7, 8].map((n) => h('option', { value: n, selected: n === v.rooms }, n === 0 ? 'Студия' : n)));
  const area = h('input', { type: 'number', name: 'area_m2', required: true, min: 1, step: 0.1, value: v.area_m2 });
  const floor = h('input', { type: 'number', name: 'floor', min: -2, max: 200, value: v.floor ?? '' });
  const price = h('input', { type: 'number', name: 'price_month', required: true, min: 1000, step: 500, value: v.price_month });
  const city = h('input', { name: 'city', required: true, list: 'city-list', value: v.city, placeholder: 'Москва' });
  const cityList = h('datalist', { id: 'city-list' }, cities.map((c) => h('option', { value: c.city })));
  const address = h('input', { name: 'address', required: true, value: v.address, placeholder: 'ул. Лесная, 12, кв. 4' });
  const description = h('textarea', { name: 'description', rows: 6, maxlength: 3000, placeholder: 'Ремонт, мебель и техника, транспорт рядом, условия заселения.' });
  description.value = v.description;
  const errors = h('div');
  const submit = h('button', { type: 'submit', class: 'btn btn-primary btn-lg' }, editing ? 'Сохранить изменения' : 'Опубликовать');

  const form = h('form', {
    class: 'panel form-grid',
    onSubmit: (e) => {
      e.preventDefault();
      const body = {
        title: title.value, kind: kind.value, rooms: Number(rooms.value), area_m2: Number(area.value),
        floor: floor.value === '' ? null : Number(floor.value), price_month: Number(price.value),
        city: city.value, address: address.value, description: description.value,
      };
      withBusy(submit, async () => {
        try {
          if (editing) {
            await api.put(`/properties/${p.id}`, body);
            toast('Изменения сохранены');
            navigate(`/property/${p.id}`);
          } else {
            const saved = await api.post('/properties', body);
            toast('Объявление опубликовано — добавьте фотографии');
            navigate(`/properties/${saved.id}/edit?photos=1`);
          }
        } catch (err) {
          errors.replaceChildren(errorBox(err));
        }
      });
    },
  },
    h('div', { class: 'span-2' }, field('Заголовок', title)),
    field('Тип жилья', kind),
    field('Комнат', rooms),
    field('Площадь, м²', area),
    field('Этаж', floor, 'Необязательно'),
    field('Город', h('span', null, city, cityList)),
    field('Цена, ₽ в месяц', price),
    h('div', { class: 'span-2' }, field('Адрес', address)),
    h('div', { class: 'span-2' }, field('Описание', description)),
    h('div', { class: 'span-2' }, errors),
    h('div', { class: 'span-2 form-actions' },
      h('a', { href: editing ? `#/property/${p.id}` : '#/landlord', class: 'btn btn-ghost' }, 'Отмена'),
      submit),
  );

  return h('div', { class: 'page narrow' },
    h('h1', null, editing ? 'Редактирование объявления' : 'Новое объявление'),
    h('p', { class: 'muted' }, editing ? 'Изменения сразу видны в поиске.' : 'Объявление появится в поиске сразу после публикации, затем можно добавить фотографии.'),
    editing && query.get('photos') && h('div', { class: 'alert alert-ok' }, 'Объявление опубликовано. Добавьте фотографии — с ними откликаются чаще.'),
    editing && photosManager(p),
    form);
}

// Управление фотографиями (ФТ-14): загрузка нескольких файлов, удаление, первая — обложка.
function photosManager(p) {
  const grid = h('div', { class: 'photo-grid' });
  const status = h('span', { class: 'muted small' });
  const render = () => {
    status.textContent = `Загружено ${p.photos.length} из 12. Первая фотография — обложка в поиске.`;
    grid.replaceChildren(...p.photos.map((ph, i) => h('figure', { class: 'photo-item' },
      h('img', { src: ph.url, alt: `Фото ${i + 1}` }),
      i === 0 && h('span', { class: 'photo-badge' }, 'Обложка'),
      h('button', {
        type: 'button', class: 'photo-del', 'aria-label': 'Удалить фото',
        onClick: async (e) => {
          e.target.disabled = true;
          try {
            await api.del(`/photos/${ph.id}`);
            p.photos = p.photos.filter((x) => x.id !== ph.id);
            render();
          } catch (err) {
            toast(err.message, 'error');
            e.target.disabled = false;
          }
        },
      }, '×'))));
  };
  const input = h('input', { type: 'file', accept: 'image/jpeg,image/png,image/webp', multiple: true, hidden: true });
  const pick = h('button', { type: 'button', class: 'btn btn-outline', onClick: () => input.click() }, '+ Добавить фото');
  input.addEventListener('change', async () => {
    const files = [...input.files];
    input.value = '';
    for (const [i, file] of files.entries()) {
      pick.disabled = true;
      pick.textContent = `Загрузка ${i + 1} из ${files.length}…`;
      try {
        p.photos.push(await api.upload(`/properties/${p.id}/photos`, file));
        render();
      } catch (err) {
        toast(`«${file.name}»: ${err.message}`, 'error');
      }
    }
    pick.disabled = false;
    pick.textContent = '+ Добавить фото';
  });
  p.photos = p.photos || [];
  render();
  return h('section', { class: 'panel photos-panel' },
    h('div', { class: 'section-head' }, h('h2', null, 'Фотографии'), pick, input),
    status, grid);
}
