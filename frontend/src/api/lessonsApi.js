import { ApiError, apiFetch } from './client.js';

// Мок-список уроков. На реальном бэкенде его заменит программа обучения.
export async function getLessons(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/lessons', { token, signal });
  if (!payload || !Array.isArray(payload.items)) {
    throw new ApiError('Сервер вернул неожиданный список уроков.');
  }
  return payload.items;
}

export async function getLesson(token, lessonId, { signal } = {}) {
  const { payload } = await apiFetch(`/api/lessons/${lessonId}`, { token, signal });
  if (!payload || typeof payload.id === 'undefined') {
    throw new ApiError('Сервер вернул неожиданные данные урока.');
  }
  return payload;
}
