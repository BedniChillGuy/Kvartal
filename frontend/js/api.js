// Клиент REST API. Все запросы идут на тот же адрес, что и сайт (/api/...),
// Nginx перенаправляет их на Go-сервер.

const TOKEN_KEY = 'kvartal.token';
const USER_KEY = 'kvartal.user';

export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

// Сессия хранится в localStorage: токен JWT и профиль пользователя.
export const session = {
  get token() {
    return localStorage.getItem(TOKEN_KEY);
  },
  get user() {
    try {
      return JSON.parse(localStorage.getItem(USER_KEY));
    } catch {
      return null;
    }
  },
  save({ token, user }) {
    localStorage.setItem(TOKEN_KEY, token);
    localStorage.setItem(USER_KEY, JSON.stringify(user));
    window.dispatchEvent(new Event('session-change'));
  },
  clear() {
    localStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(USER_KEY);
    window.dispatchEvent(new Event('session-change'));
  },
};

async function request(method, path, body) {
  const headers = {};
  const isForm = body instanceof FormData; // файлы: браузер сам выставит multipart/form-data
  if (body !== undefined && !isForm) headers['Content-Type'] = 'application/json';
  if (session.token) headers.Authorization = `Bearer ${session.token}`;

  let res;
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers,
      body: body === undefined || isForm ? body : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'Нет связи с сервером. Проверьте, что он запущен.');
  }

  if (res.status === 204) return null;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    // Токен истёк или недействителен — выходим, чтобы пользователь вошёл заново.
    if (res.status === 401 && session.token) session.clear();
    throw new ApiError(res.status, data?.error || `Ошибка сервера (${res.status})`);
  }
  return data;
}

export const api = {
  get: (path) => request('GET', path),
  post: (path, body = {}) => request('POST', path, body),
  put: (path, body) => request('PUT', path, body),
  patch: (path, body) => request('PATCH', path, body),
  del: (path) => request('DELETE', path),
  // Загрузка одного файла в поле формы field.
  upload: (path, file, field = 'photo') => {
    const form = new FormData();
    form.append(field, file);
    return request('POST', path, form);
  },
};
