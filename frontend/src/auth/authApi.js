// Запросы авторизации.
// Эндпоинты:
//   POST /api/auth/login    - вход
//   POST /api/auth/register - регистрация
//   GET  /api/me            - проверка токена и данные пользователя

export class AuthApiError extends Error {
  constructor(message, { status = 0, code = null } = {}) {
    super(message);
    this.name = 'AuthApiError';
    this.status = status;
    this.code = code;
  }
}

function errorCode(payload) {
  const error = payload && payload.error;
  return error && typeof error === 'object' ? error.code : null;
}

function errorMessage(status, code) {
  if (status === 403 && code === 'ACCOUNT_BLOCKED') return 'Аккаунт заблокирован.';
  if (status === 401) return 'Неверный email или пароль.';
  if (status === 409) return 'Пользователь с таким email уже существует.';
  if (status === 400 || status === 422) return 'Проверьте введённые данные.';
  if (status === 403) return 'Доступ запрещён.';
  if (status >= 500) return 'Сервер временно недоступен. Попробуйте позже.';
  return 'Не удалось выполнить запрос.';
}

async function request(path, options = {}) {
  let response;
  try {
    response = await fetch(path, options);
  } catch (error) {
    if (error && error.name === 'AbortError') throw error;
    throw new AuthApiError('Не удалось связаться с сервером. Проверьте подключение.');
  }

  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }

  if (!response.ok) {
    const code = errorCode(payload);
    throw new AuthApiError(errorMessage(response.status, code), {
      status: response.status,
      code,
    });
  }
  return payload;
}

function sessionFrom(payload) {
  if (!payload || typeof payload.token !== 'string' || !payload.user) {
    throw new AuthApiError('Сервер вернул неполный ответ. Попробуйте ещё раз.');
  }
  return payload;
}

export function login({ email, password }) {
  return request('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  }).then(sessionFrom);
}

export function register({ name, email, password }) {
  return request('/api/auth/register', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, email, password }),
  }).then(sessionFrom);
}

export function getMe(token, { signal } = {}) {
  return request('/api/me', {
    headers: { Authorization: 'Bearer ' + token },
    signal,
  });
}
