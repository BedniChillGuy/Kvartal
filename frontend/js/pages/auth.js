// Вход (ФТ-2) и регистрация с выбором роли (ФТ-1).

import { api, session } from '../api.js';
import { h, field, withBusy, errorBox, toast } from '../ui.js';

function home(user, next) {
  if (next) return next;
  return { landlord: '/landlord', admin: '/admin' }[user.role] || '/';
}

export async function loginPage({ query, navigate }) {
  const email = h('input', { type: 'email', name: 'email', required: true, autocomplete: 'email', placeholder: 'you@example.ru' });
  const password = h('input', { type: 'password', name: 'password', required: true, autocomplete: 'current-password' });
  const errors = h('div');
  const submit = h('button', { type: 'submit', class: 'btn btn-primary btn-block btn-lg' }, 'Войти');

  const form = h('form', {
    class: 'auth-card stack',
    onSubmit: (e) => {
      e.preventDefault();
      withBusy(submit, async () => {
        try {
          const res = await api.post('/auth/login', { email: email.value, password: password.value });
          session.save(res);
          toast(`Здравствуйте, ${res.user.full_name.split(' ')[0]}!`);
          navigate(home(res.user, query.get('next')));
        } catch (err) {
          errors.replaceChildren(errorBox(err));
        }
      });
    },
  },
    h('h1', null, 'Вход'),
    field('Электронная почта', email),
    field('Пароль', password),
    errors, submit,
    h('p', { class: 'muted center' }, 'Нет аккаунта? ', h('a', { href: '#/register' }, 'Зарегистрируйтесь')),
    h('div', { class: 'demo-hint' },
      h('strong', null, 'Демо-доступ'),
      h('div', null, 'Арендатор: tenant1@demo.ru · арендодатель: landlord1@demo.ru · администратор: admin@demo.ru. Пароль у всех: demo12345.'),
      h('div', { class: 'demo-buttons' }, [['tenant1@demo.ru', 'Арендатор'], ['landlord1@demo.ru', 'Арендодатель'], ['admin@demo.ru', 'Админ']].map(([mail, text]) =>
        h('button', { type: 'button', class: 'btn btn-outline btn-xs', onClick: () => { email.value = mail; password.value = 'demo12345'; form.requestSubmit(); } }, text)))),
  );
  return h('div', { class: 'auth-page' }, form);
}

export async function registerPage({ query, navigate }) {
  let role = query.get('role') === 'landlord' ? 'landlord' : 'tenant';
  const roleCards = [
    ['tenant', 'Ищу жильё', 'Подавать заявки, следить за договором и оплатами'],
    ['landlord', 'Сдаю жильё', 'Размещать объявления и выбирать арендаторов'],
  ].map(([value, title, text]) => {
    const input = h('input', { type: 'radio', name: 'role', value, checked: value === role, onChange: () => { role = value; } });
    return h('label', { class: 'role-card' }, input, h('span', { class: 'role-body' }, h('strong', null, title), h('small', null, text)));
  });

  const fullName = h('input', { name: 'full_name', required: true, autocomplete: 'name', placeholder: 'Иван Петров' });
  const email = h('input', { type: 'email', name: 'email', required: true, autocomplete: 'email', placeholder: 'you@example.ru' });
  const phone = h('input', { type: 'tel', name: 'phone', required: true, autocomplete: 'tel', placeholder: '+7 999 123-45-67' });
  const password = h('input', { type: 'password', name: 'password', required: true, minlength: 8, autocomplete: 'new-password' });
  const errors = h('div');
  const submit = h('button', { type: 'submit', class: 'btn btn-primary btn-block btn-lg' }, 'Создать аккаунт');

  const form = h('form', {
    class: 'auth-card stack',
    onSubmit: (e) => {
      e.preventDefault();
      withBusy(submit, async () => {
        try {
          const res = await api.post('/auth/register', {
            role, full_name: fullName.value, email: email.value, phone: phone.value, password: password.value,
          });
          session.save(res);
          toast('Аккаунт создан');
          navigate(home(res.user, query.get('next')));
        } catch (err) {
          errors.replaceChildren(errorBox(err));
        }
      });
    },
  },
    h('h1', null, 'Регистрация'),
    h('div', { class: 'role-cards', role: 'radiogroup', 'aria-label': 'Роль' }, roleCards),
    field('Имя и фамилия', fullName),
    field('Электронная почта', email),
    field('Телефон', phone, 'Арендодатель увидит его, только когда вы подадите заявку'),
    field('Пароль', password, 'Не менее 8 символов'),
    errors, submit,
    h('p', { class: 'muted center' }, 'Уже есть аккаунт? ', h('a', { href: '#/login' }, 'Войдите')),
  );
  return h('div', { class: 'auth-page' }, form);
}
