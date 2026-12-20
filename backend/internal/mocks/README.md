# Моки API

Пакет включает моки для разработки фронтенда. Переменная `MOCKS_ENABLED=true` включает
моки, `false` или отсутствие значения выключает. Настоящие обработчики при этом не меняются:
ответы существующих эндпоинтов дополняются после их выполнения, а недостающие маршруты
регистрируются отдельно.

## Структура

Моки и фикстуры сгруппированы по папкам страниц:

- `common/` - patch `GET /api/me` для шапки и всех страниц.
- `dashboard/` - `GET /api/me/dashboard` и `fixtures/dashboard.json`.
- `lesson/` - `GET /api/lessons/{id}`, `POST /api/exercises/{id}/answers`,
  `GET /api/answers/{id}` и фикстуры уроков, модулей и упражнений. Ответы из этой папки
  использует и Lesson, и Placement Test: у них общий тестовый плеер.
- `placement/` - `GET /api/placement-test/status`, `POST /api/placement-test/finish`
  и фикстуры Placement Test.
- `practice/` - `GET /api/lessons` и `fixtures/lessons.json`.
- `profile/` - `GET /api/me/profile` и `fixtures/profile.json`.
- `program/` - `GET /api/me/program` и `fixtures/program.json`.
- `settings/` - `GET` и `PATCH /api/me/settings`; значения хранятся в памяти.
- `topicsgoals/` - `GET` и `PATCH /api/me/preferences`.

В корне пакета остаются общий `Wrap`, реестры маршрутов и patch-правил, ошибки,
сидирование и типы фикстур. Пакеты страниц регистрируются в `init()`, поэтому
`backend/cmd/main.go` импортирует их через blank-import.

## Регистрация

Пакет страницы сам регистрирует свои моки в `init()`:

- для дополнения ответа реального API используется `mocks.RegisterPatch` с `mocks.PatchRule`;
- для отсутствующего эндпоинта используется `mocks.RegisterRoute` с `mocks.RouteMock`.
  Такой маршрут добавляется, только если в роутере нет настоящего эндпоинта с тем же
  методом и путём;
- для фикстур используется `mocks.RegisterFixtureModules`.

## Сейчас замокано

- `GET /api/me`: `common/me.go` — реальный API уже возвращает поля пользователя из БД и `level`;
  мок подставляет `level` из мок-результата Placement Test (или `B2`), только если `level` в БД равен `null`.
- `GET /api/me/dashboard`: `dashboard/me.dashboard.go` и `dashboard/fixtures/dashboard.json`.
  Значения статичны и не связаны с реальным прогрессом.
- `POST /api/exercises/{id}/answers`, `GET /api/answers/{id}`: `lesson/`. Закрытые задания
  проверяются по фикстурам, открытые создают `pending` и затем сразу становятся `checked`
  с фиксированной оценкой. Ответы хранятся в памяти процесса.

Маршруты `GET /api/placement-test/status` и `POST /api/placement-test/finish` (вместе с
адаптивными `POST /api/placement-test/start` и `POST /api/placement-test/answer`) реализованы
в реальном API (`backend/internal/httpapi/placement_handlers.go`), поэтому их моки
автоматически пропускаются при регистрации.

Маршруты `GET /api/me/profile`, `GET`/`PATCH /api/me/settings` и `GET`/`PATCH /api/me/preferences`
реализованы в реальном API (`backend/internal/httpapi/profile_handlers.go`), поэтому их моки
автоматически пропускаются при регистрации.

Маршруты `GET`/`POST /api/me/program`, `GET /api/lessons` и `GET /api/lessons/{lesson_id}`
реализованы в реальном API (`backend/internal/httpapi/program_handlers.go`), поэтому их моки
автоматически пропускаются при регистрации. Задания и ответы уроков теперь находятся
по путям `/api/lessons/{lesson_id}/exercises/...`.

## Мок-маршруты без контракта

Эти маршруты есть только в моках. Они вынесены в раздел «Необходимо реализовать API»
в начале [docs/CONTRACTS.md](../../../docs/CONTRACTS.md) и отсутствуют в OpenAPI:

- `GET /api/me/dashboard`.

## Уроки и тесты

`lesson/fixtures/` содержит 4 мок-модуля (900101-900104) с 14 упражнениями всех девяти
типов, а `placement/fixtures/` - модуль Placement Test (900001) с 3 вопросами.
При старте `seed_mock_tests.go` записывает их в обычные таблицы `modules` и `exercises`,
чтобы фронтенд ходил в настоящие `GET /api/modules/{id}` и `/exercises`. Так как эти
read-маршруты сейчас отдают только модули из материала, мок дополнительно создаёт
служебного пользователя, материал и `llm_request`.

| Папка | Модуль | Урок | Тема | Что проверяет |
|---|---|---|---|---|
| `lesson/fixtures` | `900101` | `920101` | Путешествия | 4 лексических типа |
| `lesson/fixtures` | `900102` | `920102` | Бизнес | 3 грамматических типа |
| `lesson/fixtures` | `900103` | `920103` | IT | 2 открытых вопроса |
| `lesson/fixtures` | `900104` | `920104` | IT | Смешанный тест, 5 вопросов |
| `placement/fixtures` | `900001` | нет | IT | Placement Test, 3 вопроса A1 |

Опубликованные модули нельзя менять из-за триггеров БД, поэтому существующие мок-модули
не перезаписываются. Для обновления фикстур удалите модули `900001`-`900104` и
перезапустите бэкенд.
