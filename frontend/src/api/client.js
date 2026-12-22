// Общий HTTP-клиент для страниц обучения и тестов.

export class ApiError extends Error {
  constructor(message, { status = 0, code = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

function errorMessage(status, code, payload) {
  const raw = payload && payload.error;
  const detail = raw && typeof raw === 'object' ? raw.message : null;
  if (status === 403 && code === 'ACCOUNT_BLOCKED') return 'Аккаунт заблокирован.';
  if (status === 401) return 'Сессия истекла. Войдите снова.';
  if (status === 404) return detail || 'Не найдено.';
  if (status === 400 || status === 422) return detail || 'Проверьте введённые данные.';
  if (status >= 500) return 'Сервер временно недоступен. Попробуйте позже.';
  return detail || 'Не удалось выполнить запрос.';
}

export async function apiFetch(path, { token, method = 'GET', body, headers = {}, signal } = {}) {
  const requestHeaders = { ...headers };
  if (token) requestHeaders.Authorization = 'Bearer ' + token;
  if (body !== undefined) requestHeaders['Content-Type'] = 'application/json';

  let response;
  try {
    response = await fetch(path, {
      method,
      headers: requestHeaders,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch (error) {
    if (error && error.name === 'AbortError') throw error;
    throw new ApiError('Не удалось связаться с сервером. Проверьте подключение.');
  }

  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }

  if (!response.ok) {
    const raw = payload && payload.error;
    const code = raw && typeof raw === 'object' ? raw.code : null;
    throw new ApiError(errorMessage(response.status, code, payload), {
      status: response.status,
      code,
    });
  }
  return { status: response.status, payload };
}

export function newIdempotencyKey() {
  if (crypto.randomUUID) return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-');
}
