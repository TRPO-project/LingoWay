# Моки API

Для проверки обычной программы и заданий дня оставьте `MOCKS_ENABLED=false`.
Стартовые уроки загружает [миграция курса](../database/seed_course.go).
Переменная `MOCKS_ENABLED=true` включает дополнительные маршруты и демонстрационные
данные для локальной разработки фронтенда. Если переменная отсутствует, моки отключены.

## Структура

Моки и фикстуры сгруппированы по папкам страниц.

- `common/` - patch `GET /api/me` для шапки и всех страниц.
- `dashboard/` - `GET /api/me/dashboard` и `fixtures/dashboard.json`.
- `lesson/` - `GET /api/lessons/{id}`, `POST /api/exercises/{id}/answers`,
  `GET /api/answers/{id}` и фикстуры уроков, модулей и упражнений.
- `placement/` - `GET /api/placement-test/status`, `POST /api/placement-test/finish`
  и фикстуры Placement Test.
- `practice/` - `GET /api/lessons` и `fixtures/lessons.json`.
- `profile/` - `GET /api/me/profile` и `fixtures/profile.json`.
- `program/` - `GET /api/me/program` и `fixtures/program.json`.
- `settings/` - `GET` и `PATCH /api/me/settings`. Мок хранит значения в памяти.
- `topicsgoals/` - `GET` и `PATCH /api/me/preferences`.

В корне пакета остаются общий `Wrap`, реестры маршрутов и patch-правил, ошибки,
сидирование и типы фикстур. Пакеты страниц регистрируются в `init()`, поэтому
`backend/cmd/main.go` импортирует их через blank-import.

## Регистрация

Пакет страницы сам регистрирует свои моки в `init()`.

- Для дополнения ответа реального API используется `mocks.RegisterPatch` с `mocks.PatchRule`.
- Для отсутствующего эндпоинта используется `mocks.RegisterRoute` с `mocks.RouteMock`.
  Такой маршрут добавляется, только если в роутере нет настоящего эндпоинта с тем же
  методом и путём.
- Для фикстур используется `mocks.RegisterFixtureModules`.

## Где работают моки

- Для `GET /api/me` код из `common/me.go` подставляет уровень из демонстрационного
  входного теста или `B2`, если `level` в БД равен `null`. Уровень в самой БД остаётся прежним.
- За `POST /api/exercises/{id}/answers` и `GET /api/answers/{id}` отвечает `lesson/`.
  Закрытые задания проверяются по фикстурам. Открытые ответы получают статус `pending`,
  а при следующем чтении переходят в `checked` с фиксированной оценкой.
  Ответы хранятся в памяти процесса. В обычных уроках идёт отдельный запрос
  `POST /api/lessons/{lesson_id}/exercises/{exercise_id}/answers`.

Маршруты `GET /api/me/dashboard`, `GET /api/me/program`, `GET /api/lessons`, `GET /api/lessons/{id}`,
`GET /api/me/profile`, `GET`/`PATCH /api/me/settings`, `GET`/`PATCH /api/me/preferences`,
`GET /api/placement-test/status` и `POST /api/placement-test/finish` реализованы в реальном API,
поэтому их моки автоматически пропускаются при регистрации.

## Уроки и тесты

`lesson/fixtures/` содержит 4 мок-модуля (900101-900104) с 14 упражнениями всех девяти
типов, а `placement/fixtures/` - модуль Placement Test (900001) с 3 вопросами.
При старте с включёнными моками `seed_mock_tests.go` записывает их в таблицы
`modules` и `exercises`, создаёт служебного пользователя, материал и `llm_request`.
У этих записей отдельный владелец. `GET /api/modules/{id}` проверяет владельца,
поэтому участники курса и гости не получают доступ к модулям по ID из таблицы.
Мок проверки ответов на упражнения берёт задания из реестра фикстур.

| Папка | Модуль | Урок | Тема | Что проверяет |
|---|---|---|---|---|
| `lesson/fixtures` | `900101` | `920101` | Путешествия | 4 лексических типа |
| `lesson/fixtures` | `900102` | `920102` | Бизнес | 3 грамматических типа |
| `lesson/fixtures` | `900103` | `920103` | IT | 2 открытых вопроса |
| `lesson/fixtures` | `900104` | `920104` | IT | Смешанный тест, 5 вопросов |
| `placement/fixtures` | `900001` | нет | IT | Placement Test, 3 вопроса A1 |

Используйте отдельную локальную БД для моков. При повторном запуске сервер использует
готовые модули служебного владельца с привязкой к служебному материалу. При совпадении
ID с чужой записью или конфликте ID задания транзакция заполнения откатывается.
В логах появляется `mocks: seed mock tests`. Для проверки изменённых фикстур
запустите бэкенд на новой тестовой БД.
