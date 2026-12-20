import { ApiError, apiFetch } from './client.js';

// Уроки программы пользователя.
// API страницы:
//   GET /api/lessons?limit=100 - список уроков программы.
//   GET /api/lessons/{lesson_id} - детали урока с theory и vocabulary.
// Уроки создаются только после генерации программы.
export async function getLessons(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/lessons?limit=100', { token, signal });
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
