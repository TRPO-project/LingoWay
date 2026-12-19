// Запросы целей и недельной нагрузки.
// GET/PATCH /api/me/preferences пока есть только в моках.

export class PreferencesApiError extends Error {
  constructor(message, { status = 0, code = null } = {}) {
    super(message);
    this.name = 'PreferencesApiError';
    this.status = status;
    this.code = code;
  }
}

function errorCode(payload) {
  const error = payload && payload.error;
  return error && typeof error === 'object' ? error.code : null;
}

function errorMessage(status, payload, code) {
  const error = payload && payload.error;
  const detail = error && typeof error === 'object' ? error.message : null;
  if (status === 403 && code === 'ACCOUNT_BLOCKED') return 'Аккаунт заблокирован.';
  if (status === 401) return 'Сессия истекла. Войдите снова.';
  if (status === 400 || status === 422) return detail || 'Проверьте выбранные значения.';
  if (status === 404) return 'Настройки обучения пока недоступны на сервере.';
  if (status >= 500) return 'Сервер временно недоступен. Попробуйте позже.';
  return 'Не удалось выполнить запрос.';
}

async function request(path, { token, method = 'GET', body, signal } = {}) {
  const headers = { Authorization: 'Bearer ' + token };
  if (body !== undefined) headers['Content-Type'] = 'application/json';

  let response;
  try {
    response = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch (error) {
    if (error && error.name === 'AbortError') throw error;
    throw new PreferencesApiError('Не удалось связаться с сервером. Проверьте подключение.');
  }

  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }

  if (!response.ok) {
    const code = errorCode(payload);
    throw new PreferencesApiError(errorMessage(response.status, payload, code), {
      status: response.status,
      code,
    });
  }
  return payload;
}

export function getPreferences(token, { signal } = {}) {
  return request('/api/me/preferences', { token, signal });
}

export function savePreferences(token, preferences) {
  return request('/api/me/preferences', {
    token,
    method: 'PATCH',
    body: preferences,
  });
}
