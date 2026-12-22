// Манифест задаёт порядок в меню, в поиске и в навигации между статьями.
export const repo = 'https://github.com/TRPO-project/LingoWay';
export const publicUrl = 'https://trpo-project.github.io/LingoWay/';
export const categories = [
  ['Начало работы', [
    ['overview', 'Обзор', 'home'],
    ['start', 'Установка и запуск', 'rocket', 'README.md'],
    ['lesson', 'Первый урок с ИИ', 'spark', 'docs/LESSON.md'],
  ]],
  ['Разработка', [
    ['guide', 'Карта проекта', 'layers', 'docs/PROJECT_GUIDE.md'],
    ['frontend', 'Фронтенд', 'layout', 'docs/FRONTEND.md'],
    ['backend', 'Бэкенд', 'server', 'docs/BACKEND.md'],
    ['database', 'База данных', 'db', 'docs/DATABASE.md'],
    ['mocks', 'Моки для разработки', 'box', 'backend/internal/mocks/README.md'],
  ]],
  ['Генерация с ИИ', [
    ['generation', 'Материалы и LLM', 'spark', 'docs/LLM_MATERIALS.md'],
    ['tasks', 'Задачи и тесты', 'checks', 'docs/AI_TASKS.md'],
    ['examples', 'Примеры генерации', 'book', 'docs/LLM_GENERATION_TRIALS.md'],
  ]],
  ['Справочники', [
    ['api', 'HTTP API', 'code', 'docs/CONTRACTS.md'],
    ['openapi', 'Спецификация OpenAPI', 'file', 'docs/be3/DESIGN.md'],
  ]],
];
// Локальная версия делит домен с приложением. В GitHub Pages есть только статьи.
function siteAt(base, standalone) {
  const pages = categories.flatMap(([group, entries]) =>
    entries.map(([slug, name, icon, file]) => ({
      slug, name, icon, group, file, href: slug === 'overview' ? base : base + slug + '/',
    })));
  return { base, standalone, pages, pageFor: slug => pages.find(page => page.slug === slug) };
}
export const embedded = siteAt('/docs/', false);
export const githubPages = siteAt(new URL(publicUrl).pathname, true);

export const downloads = [
  'docs/schema.sql', 'docs/exercise-examples.json', 'docs/exercise-templates.json',
  'docs/be3/openapi.json', 'docs/be3/images/be3-api-flow.png', 'docs/be3/images/be3-database.png',
];

export const guides = [
  ['guide', 'Как связаны экраны, запросы к API и таблицы PostgreSQL.', 'blue'],
  ['frontend', 'Компоненты React, маршруты и состояние интерфейса.', 'cyan'],
  ['backend', 'Сервисы Go, обработчики Gin и правила работы с данными.', 'purple'],
  ['generation', 'Подготовка текста, оценка уровня и генерация упражнений.', 'amber'],
  ['database', 'Таблицы, связи, ограничения и миграции PostgreSQL.', 'mint'],
  ['api', 'Методы, параметры запросов и примеры ответов сервера.', 'rose'],
];

export const shortcuts = [
  ['generation', 'фоновая-генерация', 'Как работает фоновая генерация'],
  ['generation', 'настройки', 'Как подключить провайдера модели'],
  ['guide', 'проверки-при-разработке', 'Как запустить тесты с PostgreSQL'],
  ['start', 'первый-администратор', 'Как назначить первого администратора'],
];
