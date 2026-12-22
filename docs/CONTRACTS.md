# API-контракты

## Необходимо реализовать API

Все маршруты из таблицы, ранее требовавшиеся фронтенду (`GET /api/me`, `GET /api/me/dashboard`,
`GET /api/me/program`, `GET /api/lessons`, `GET /api/lessons/{lesson_id}`, `GET /api/me/profile`,
`GET`/`PATCH /api/me/settings`, `GET`/`PATCH /api/me/preferences`, а также `GET /api/placement-test/status`
и `POST /api/placement-test/finish`), реализованы на бэкенде и описаны в разделах ниже.

## Общая проектируемая модель v0.2: пользователи, модули и задания

Модуль содержит несколько заданий и имеет название, тему и сложность A1–C2. У пользователя пока только базовая учётная запись. Прогресс и личный словарь отложены.

- [Общая схема](DATABASE.md) и [справочный SQL](schema.sql) описывают сущности проекта. Текущий набор таблиц создаёт [миграция приложения](../backend/internal/database/migrate.go).
- [Шаблоны](exercise-templates.json) и [примеры заданий](exercise-examples.json): девять типов из документа эксперта.
- [OpenAPI v0.2](be3/openapi.json): модули, материалы, задания, отдельные ответы и единая очередь `llm_requests`.

Контракт изменён относительно v0.1: числовые ID вместо UUID, `/modules` вместо `/exercise-sets`, `/llm-requests` вместо `/jobs`, отдельная отправка ответа вместо попытки прохождения. `answer_key`, `explanation` до проверки и `password_hash` не выдаются в публичных DTO. У модуля нет публичного автора: служебный `created_by_user_id` не входит в запросы и ответы API. Публичный системный модуль может не иметь создателя; приватный модуль сохраняет внутреннего владельца для контроля доступа.

Сервер предоставляет авторизацию, каталог, избранное, выбор тем, административные маршруты, подготовку исходного текста и генерацию упражнений. В интерфейсе разбор готового урока выполняет `POST /api/modules/{module_id}/results`. Отдельная отправка ответа с сохранением в профиль описана как будущая операция. [Руководство по сервису](PROJECT_GUIDE.md) · [OpenAPI](be3/openapi.json).

## Материалы и базовое подключение LLM

Полное описание реализованного модуля, включая запуск, настройки, API, примеры запросов и ответов, ограничения и устройство очереди, находится в едином документе [LLM_MATERIALS.md](LLM_MATERIALS.md).

Материалы и сгенерированные по ним модули доступны в общем режиме. Оба запроса создания отвечают `202` и возвращают в заголовке `Location` адрес созданного ресурса. По нему клиент читает статус, а после готовности модуля запрашивает его упражнения. Устаревшим клиентам по-прежнему доступен отдельный статус фоновой задачи.

## Состояние API и учётная запись

| Метод и путь | Запрос | Успешный ответ |
|---|---|---|
| `GET /api/health` | Без авторизации | `200` и `{"status":"ok"}` от HTTP-сервера. |
| `POST /api/auth/register` | JSON с `email`, `password` длиной от 6 символов и `name` | `201`, поля `token` и `user`. Новая учётная запись получает роль `student`. |
| `POST /api/auth/login` | JSON с `email` и `password` | `200`, поля `token` и `user`. |
| `GET /api/me` | Заголовок `Authorization: Bearer <токен>` | `200`, поля `user_id` и `role` по данным текущей учётной записи. |
| `GET /api/admin/dashboard` | Токен пользователя с действующей ролью `admin` | `200` и `{"message":"Admin panel"}`. Фронтенд проверяет этим запросом доступ к разделу «Управление». |

Укажите непустое после удаления пробелов имя. Пароль для регистрации должен содержать минимум 6 символов и занимать до 72 байт в UTF-8 по ограничению bcrypt.

Токен действует 24 часа. Защищённые маршруты проверяют текущую роль и блокировку учётной записи при каждом запросе. При входе с неверными учётными данными сервер отвечает `401`, заблокированной записи соответствует `403` с кодом `ACCOUNT_BLOCKED`. [Обработчики регистрации и входа](../backend/internal/httpapi/auth.go) · [Маршрутизатор](../backend/internal/httpapi/router.go).

Кнопка «Выйти» удаляет токен из сессии вкладки. API продолжает проверять срок JWT и текущее состояние аккаунта при каждом предъявлении токена.

### Пример входа

**Запрос:**
```json
{
  "email": "user@mail.com",
  "password": "example-password"
}
```

**Ответ (успех):**
```json
{
  "token": "eyJhbGci...",
  "user": { "id": 1, "email": "user@mail.com", "name": "Иван", "role": "student", "is_blocked": false, "created_at": "2026-10-15T10:00:00Z" }
}
```

**Ответ (ошибка):**
```json
{
  "error": "Invalid email or password"
}
```

## Каталог материалов

Все запросы требуют заголовок `Authorization: Bearer <токен>`. Бизнес-ошибки и ошибки состояния аккаунта возвращаются в формате `{"error": {"code": "...", "message": "..."}}`. Отсутствующий или недействительный токен даёт `401` с `{"error": "текст"}`. Проверка роли для административного маршрута возвращает `403` в том же строковом формате.

Списки: `{"items": [...], "limit": 20, "offset": 0, "has_more": false}`.
Параметры `limit` (1–100, по умолчанию 20) и `offset` (с 0).

### GET /api/topics
Список тем. Элемент: `{"id": 1, "slug": "it", "name": "IT"}`.

### GET /api/catalog/materials
Список материалов, сначала новые. Полный текст не возвращается.

| Параметр | Значение |
|---|---|
| `topic_id` | один или несколько ID темы: `1` или `1,3` |
| `level` | один или несколько уровней: `B1` или `B1,B2` |
| `favorite` | `true` только избранное, `false` только не избранное |
| `q` | поиск по названию, до 100 символов |
| `limit`, `offset` | постраничная выдача |

Условия объединяются через «и», несколько значений внутри одного параметра через «или».

```json
{
  "items": [
    {
      "id": 2, "topic_id": 1, "level": "B2", "type": "link",
      "title": "Go tour", "description": "Интерактивный тур",
      "url": "https://go.dev/tour/", "is_favorite": false,
      "created_at": "2026-11-12T10:00:00Z"
    }
  ],
  "limit": 20, "offset": 0, "has_more": false
}
```

### GET /api/catalog/materials/{id}
Полный материал: поля списка плюс `body` (текст для `type: "text"`, иначе `null`) и `updated_at`.
`type: "text"` означает «читать на сайте» (поле `body`), `type: "link"` означает «открыть внешнюю ссылку» (поле `url`).

### PUT /api/catalog/materials/{id}/favorite
Добавить в избранное. Ответ 204, повтор ничего не меняет. 404, если материала нет.

### DELETE /api/catalog/materials/{id}/favorite
Убрать из избранного. Ответ 204 (также если материала не было в избранном).

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_QUERY` | неверный параметр фильтра или постраничной выдачи |
| 400 `INVALID_ID` | идентификатор не число |
| 401 | нет или неверный токен |
| 404 `NOT_FOUND` | материала нет |
| 500 `INTERNAL_ERROR` | внутренняя ошибка |

## Каталог: админ-API

Требуется роль `admin`. Запрос без токена получает 401, запрос обычного пользователя получает 403. Сервер читает роль из базы при каждом обращении, поэтому изменение прав действует со следующего запроса. Формат ошибок и пагинации совпадает с пользовательским каталогом.

### GET /api/admin/catalog/materials
Список материалов, сначала новые. Параметры `topic_id`, `level`, `q`, `limit`, `offset` как у `GET /api/catalog/materials`. Допустимые значения `favorite` — `true` и `false`. Они оставляют список без фильтра по избранному. Некорректное значение даёт `400 INVALID_QUERY`. Полный текст (`body`) в списке не возвращается.

### GET /api/admin/catalog/materials/{id}
Полный материал: поля списка плюс `body` и `updated_at`. 404, если материала нет.

### POST /api/admin/catalog/materials
Создать материал. Ответ 201 с созданным материалом.

```json
{
  "topic_id": 1,
  "level": "B1",
  "type": "text",
  "title": "What is an algorithm?",
  "description": "Короткое введение",
  "body": "An algorithm is a set of steps to solve a problem."
}
```

Для `type: "link"` вместо `body` указывается `url`:

```json
{
  "topic_id": 1,
  "level": "B2",
  "type": "link",
  "title": "Go tour",
  "url": "https://go.dev/tour/"
}
```

Правила:
| Поле | Правило |
|---|---|
| `topic_id` | существующая тема |
| `level` | `A1`, `A2`, `B1`, `B2`, `C1`, `C2` |
| `type` | `text` или `link` |
| `title` | 1–200 символов (пробелы по краям обрезаются) |
| `description` | необязательно, до 500 символов; пустая строка превращается в `null` |
| `body` | обязательно для `text` (непустой, до 100 000 символов), не указывается для `link` |
| `url` | обязательно для `link` (только `http://` или `https://`, без пробелов, до 2048 символов), не указывается для `text` |

Неизвестные поля в теле запрещены (400).

### PUT /api/admin/catalog/materials/{id}
Полная замена: передаются все поля, как при создании (в том числе можно сменить `type`). Поля, которые не относятся к типу, очищаются, `description: null` убирает описание. Ответ 200 с обновлённым материалом.

### DELETE /api/admin/catalog/materials/{id}
Удалить материал (отметки избранного у пользователей удаляются вместе с ним). Ответ 204, 404 если материала нет.

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | тело не JSON, неизвестное поле, лишние данные после объекта |
| 400 `INVALID_ID` | идентификатор не число |
| 413 `REQUEST_TOO_LARGE` | тело больше 1 МиБ |
| 422 `INVALID_INPUT` | данные не прошли проверку (в `message` указано поле) |
| 422 `TOPIC_NOT_FOUND` | темы с таким `topic_id` нет |
| 404 `NOT_FOUND` | материала нет |

## Пользователи: админ-API

Доступно только роли `admin`: без токена 401, с токеном обычного пользователя 403.
Формат ошибок и пагинации как у каталога. В ответах нет хэша пароля.

Объект пользователя:
```json
{"id": 2, "email": "student@example.com", "name": "Student", "role": "student", "is_blocked": false, "created_at": "2026-11-12T10:00:00Z"}
```

### GET /api/admin/users
Список, сначала новые. Параметры: `role` (`student`, `teacher`, `admin`), `blocked` (`true` или `false`), `q` (поиск по email и имени без учёта регистра, до 100 символов), `limit`, `offset`. Ответ: `{"items": [...], "limit": 20, "offset": 0, "has_more": false}`.

### GET /api/admin/users/{id}
Один пользователь. 404, если нет.

### PATCH /api/admin/users/{id}
Частичное изменение: `{"role": "admin"}` и/или `{"is_blocked": true}`, нужно хотя бы одно поле. Через админку назначаются роли `student` и `admin`. Ответ 200 с обновлённым пользователем.

| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | не JSON, неизвестное поле, лишние данные |
| 400 `INVALID_ID`, `INVALID_QUERY` | неверный идентификатор или параметр |
| 403 `FORBIDDEN` | права администратора были отозваны во время запроса |
| 404 `NOT_FOUND` | пользователя нет |
| 409 `CANNOT_MODIFY_SELF` | администратор меняет свой аккаунт |
| 409 `LAST_ADMIN` | операция оставила бы систему без активного администратора |
| 422 `INVALID_INPUT` | пустое тело, неизвестная или недопустимая роль |

### Блокировка
Заблокированный пользователь получает `403` с кодом `ACCOUNT_BLOCKED` («Аккаунт заблокирован.») при входе (`POST /api/auth/login`, после проверки пароля) и при любом защищённом запросе с ранее выданным токеном. Права проверяются в БД при каждом запросе, поэтому блокировка и смена роли действуют сразу, повторный вход не нужен. Токен удалённого пользователя возвращает 401. Эти ошибки приходят в формате `{"error": {"code", "message"}}`, остальные ошибки `/api/auth/*` пока строкой.

## Темы: админ-API

Доступно только роли `admin` (без токена 401, обычный пользователь 403). Список тем админ получает тем же
`GET /api/topics`, что и все пользователи. Формат ошибок как у остальных админских эндпоинтов.

Объект темы: `{"id": 11, "slug": "english-b2", "name": "English B2"}`.

### POST /api/admin/topics
Создать тему. Ответ 201.

```json
{"slug": "english-b2", "name": "English B2"}
```

`slug`: строчные латинские буквы, цифры и дефисы (`business-english`), до 50 символов. Это стабильный ключ, после создания
не меняется. `name`: 1–100 символов.

### PATCH /api/admin/topics/{id}
Переименовать: `{"name": "English for B2"}`. Ответ 200 с темой. Попытка передать `slug` даёт 422.

### DELETE /api/admin/topics/{id}
Удалить тему. Ответ 204. Если на тему ссылаются материалы или модули, удаление запрещено (409).

| Код | Когда |
|---|---|
| 400 `INVALID_JSON`, `INVALID_ID` | не JSON, неизвестное поле, неверный идентификатор |
| 404 `NOT_FOUND` | темы нет |
| 409 `TOPIC_SLUG_EXISTS` | тема с таким `slug` уже есть |
| 409 `TOPIC_IN_USE` | на тему ссылаются материалы или модули |
| 422 `INVALID_INPUT` | неверные `slug` или `name`, пустое тело, попытка изменить `slug` |

## Прогресс по уровням и личный словарь

Все запросы требуют `Authorization: Bearer <токен>`. Пользователь определяется по токену, в ответ добавляется `Cache-Control: private, no-store`. Формат ошибок и пагинации единый с каталогом. Неизвестные поля в теле `POST` запрещены (`400 INVALID_JSON`), размер тела ограничен 16 КиБ (`413 REQUEST_TOO_LARGE`).

Прогресс считается по переходам уровней CEFR на основе слов из личного словаря пользователя с учётом экспоненциальной кривой забывания Эббингауза:
`R(t) = exp(-t / stability_days)`, где `t` — число дней с `last_reviewed_at`.
Коэффициент забывчивости слова равен `1 - R(t)`. При `repetitions = 0` (слово ещё не отвечено верно или последняя попытка была с ошибкой) вклад слова равен `0`, а `needs_review = true`. При каждом верном повторении `stability_days` удваивается (с 3 до 365 дней), при ошибке — уменьшается вдвое (до минимума 0.5 дня) и `repetitions` сбрасывается в `0`. Порог повторения: `R(t) < 0.5`.

Целевые пороги слов по переходам:
- `A1 -> A2`: 500 слов уровня `A1`
- `A2 -> B1`: 1000 слов уровня `A2`
- `B1 -> B2`: 1500 слов уровня `B1`
- `B2 -> C1`: 2000 слов уровня `B2`
- `C1 -> C2`: 2500 слов уровней `C1` и `C2`

### GET /api/me/progress
Прогресс по уровням и сводка по забывчивости:

```json
{
  "summary": {
    "total_words": 42,
    "effective_words": 35.62,
    "average_retention": 0.8481,
    "average_forgetting_coefficient": 0.1519,
    "words_due_for_review": 5
  },
  "levels": [
    {
      "from_level": "A1",
      "to_level": "A2",
      "target_words": 500,
      "words_total": 20,
      "effective_words": 18.4,
      "progress_percent": 3.68,
      "average_retention": 0.92,
      "forgetting_coefficient": 0.08,
      "words_due_for_review": 1
    }
  ],
  "forgetting_model": {
    "formula": "R(t) = exp(-t / stability_days)",
    "initial_stability_days": 3,
    "review_threshold": 0.5
  }
}
```

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | тело не JSON, неизвестное поле, лишние данные после объекта |
| 400 `INVALID_ID`, `INVALID_QUERY` | неверный идентификатор или параметр фильтра |
| 401 `UNAUTHORIZED` | нет токена или пользователь удалён |
| 403 `ACCOUNT_BLOCKED` | аккаунт заблокирован |
| 404 `NOT_FOUND` | слово или доступное задание не найдены |
| 413 `REQUEST_TOO_LARGE` | тело больше 16 КиБ |
| 422 `INVALID_INPUT` | неверные данные запроса |
| 422 `TOPIC_NOT_FOUND` | указанной темы не существует |

## Задание дня

Все запросы требуют `Authorization: Bearer <токен>`, в ответ добавляется `Cache-Control: private, no-store`. На каждый календарный день (UTC) у пользователя формируется одно «Задание дня» из 5 пунктов:
1. В первую очередь включаются слова из личного словаря (`user_dictionary_words`), которые начали забываться (`forgetting_coefficient >= 0.25` или `repetitions = 0`), отсортированные по убыванию забывчивости. Если у слова есть перевод или определение — строится вопрос `single_choice` из 4 вариантов; иначе — карточка самопроверки `word_recall`.
2. Оставшиеся слоты до 5 добираются из заданий курса (`course_exercises`) по уровню и выбранным темам пользователя, а при нехватке — из стартового банка `placement_questions`.

Ответ на пункт задания дня засчитывается в активность дашборда (`streak` и `minutes`), автоматически обновляет кривую забывания слова в личном словаре (для `dictionary_review`) и сохраняет целевые слова из `course_exercise` в словарь.

### GET /api/me/daily-task
Возвращает задание дня на сегодня (при первом обращении за день создаёт его автоматически). `answer_key` не выдаётся, а `explanation` возвращается только для уже отвеченных пунктов (`answered: true`).

```json
{
  "id": 1,
  "date": "2026-12-20",
  "status": "pending",
  "total_items": 5,
  "completed_items": 0,
  "correct_items": 0,
  "dictionary_words_count": 2,
  "created_at": "2026-12-20T10:00:00Z",
  "completed_at": null,
  "items": [
    {
      "id": 10,
      "position": 1,
      "source": "dictionary_review",
      "dictionary_word_id": 33,
      "course_exercise_id": null,
      "placement_question_id": null,
      "level": "B1",
      "type": "vocabulary_gap",
      "instruction": "Выберите правильный перевод слова из вашего словаря.",
      "question_text": "algorithm",
      "content": {
        "format": "single_choice",
        "options": [
          {"id": "c1", "text": "алгоритм"},
          {"id": "c2", "text": "база данных"},
          {"id": "c3", "text": "переменная"},
          {"id": "c4", "text": "обстоятельство"}
        ]
      },
      "answered": false,
      "is_correct": null,
      "explanation": null,
      "answered_at": null
    }
  ]
}
```

### POST /api/me/daily-task/items/{id}/answer
Отправить ответ на пункт задания дня. Для `single_choice` / `matching` / `word_order` формат `response` совпадает с форматом упражнений курса; для `word_recall` — `{"format": "word_recall", "remembered": true}`.

```json
{
  "response": {
    "format": "single_choice",
    "choice_id": "c1"
  }
}
```

Ответ `200`:
```json
{
  "item": { "id": 10, "answered": true, "is_correct": true, "explanation": "algorithm — алгоритм." },
  "daily_task": {
    "id": 1, "date": "2026-12-20", "status": "in_progress",
    "total_items": 5, "completed_items": 1, "correct_items": 1,
    "dictionary_words_count": 2, "created_at": "2026-12-20T10:00:00Z", "completed_at": null
  },
  "dictionary_review_synced": true
}
```

### GET /api/me/daily-task/history
Постраничная история заданий дня пользователя (сначала свежие). Параметры: `limit` (1–100, по умолчанию 20), `offset`. Ответ: `{"items": [...], "limit": 20, "offset": 0, "has_more": false}`.

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON`, `INVALID_ID`, `INVALID_QUERY` | неверный JSON, неизвестное поле, идентификатор или параметр пагинации |
| 401 `UNAUTHORIZED` | нет токена или пользователь удалён |
| 403 `ACCOUNT_BLOCKED` | аккаунт заблокирован |
| 404 `NOT_FOUND` | пункт задания дня не найден или принадлежит другому пользователю |
| 409 `ITEM_ALREADY_ANSWERED` | ответ на этот пункт уже был отправлен |
| 413 `REQUEST_TOO_LARGE` | тело больше 16 КиБ |
| 422 `INVALID_INPUT` | отсутствует `response` или неверный формат ответа |
| 503 `DAILY_TASK_UNAVAILABLE` | нет доступных заданий для генерации |

## Дашборд пользователя

Требует `Authorization: Bearer <токен>`, в ответ добавляется `Cache-Control: private, no-store`. Агрегирует реальные данные пользователя из профиля (`user_profiles`), программы обучения (`user_program_modules`, `course_modules`, `course_exercise_attempts`), личного словаря (`user_dictionary_words`) и истории активности (`answers`, `placement_session_answers`). Работает также для нового пользователя до прохождения Placement Test или генерации программы (`continue_learning: null`).

### GET /api/me/dashboard

```json
{
  "streak": {
    "days": 4,
    "today": 1
  },
  "weekly_progress": {
    "percent": 67,
    "status": "on_track"
  },
  "words_learned": {
    "total": 25,
    "this_week": 6
  },
  "minutes": {
    "total": 90,
    "this_week": 20
  },
  "continue_learning": {
    "lesson_id": 14,
    "unit": "Юнит 2",
    "unit_title": "IT",
    "lesson_number": 2,
    "lesson_count": 5,
    "title": "Algorithms",
    "skills": ["Лексика", "Грамматика"]
  },
  "today_actions": [
    {
      "id": "lesson-14",
      "kind": "lesson",
      "title": "Продолжить: Algorithms",
      "href": "/lessons/14"
    },
    {
      "id": "review-3",
      "kind": "review",
      "title": "Повторить 3 слова",
      "href": "/progress"
    },
    {
      "id": "daily-goal-10",
      "kind": "practice",
      "title": "Ещё 10 мин до дневной цели",
      "href": "/practice"
    }
  ]
}
```

Правила расчёта:
- `streak.days` — число последовательных UTC-дней с учебной активностью (если сегодня активности ещё не было, но была вчера — серия сохраняется, а `streak.today` равен `0`; иначе `1`).
- `minutes` — оценка времени занятий по учебным сессиям (события с паузой до 10 минут объединяются в одну сессию; `this_week` считается с понедельника 00:00 UTC).
- `weekly_progress` — процент `minutes.this_week` от `user_profiles.weekly_goal_minutes` (по умолчанию 30 мин, не выше 100%) и темп (`ahead`, `on_track`, `behind`) относительно дня недели.
- `words_learned` — число слов в личном словаре с `correct_count > 0` (`total` и добавленных с начала недели `this_week`).
- `continue_learning` — первый незавершённый модуль из программы пользователя (`null`, если программа не сгенерирована или все модули пройдены).
- `today_actions` — до 3 актуальных шагов (задание дня, если оно ещё не выполнено, текущий урок или генерация программы, повторение забытых слов из словаря, остаток до дневной цели, выбор тем). Действие задания дня имеет `kind: "daily_task"` и ведёт на `/daily-task`.

### Ошибки
| Код | Когда |
|---|---|
| 401 `UNAUTHORIZED` | нет токена или пользователь удалён |
| 403 `ACCOUNT_BLOCKED` | аккаунт заблокирован |
| 500 `INTERNAL_ERROR` | внутренняя ошибка |

## Профиль, настройки и предпочтения пользователя

Все запросы требуют `Authorization: Bearer <токен>`. Пользователь определяется по токену, в ответ добавляется `Cache-Control: private, no-store`. Формат ошибок единый: `{"error": {"code": "...", "message": "..."}}`. Неизвестные поля в теле `PATCH` запрещены (`400 INVALID_JSON`), размер тела ограничен 16 КиБ (`413 REQUEST_TOO_LARGE`).

Если пользователь ещё не сохранял настройки или цели, `GET`-маршруты возвращают значения по умолчанию (`daily_goal_minutes: 30`, `weekly_goal_minutes: 30`, `notifications: true`, `difficulty: "adaptive"`, `language_variant: "US"`, `goals: ["travel", "work"]`). При первом `PATCH` запись в `user_profiles` создаётся автоматически.

### GET /api/me
Возвращает данные текущей учётной записи (без `password_hash`). Поле `user_id` дублирует `id` для обратной совместимости. Поле `level` равно `null`, пока не пройден Placement Test.

```json
{
  "id": 1,
  "user_id": 1,
  "email": "user@mail.com",
  "name": "Иван",
  "role": "student",
  "is_blocked": false,
  "level": null,
  "created_at": "2026-10-15T10:00:00Z"
}
```

### GET /api/me/profile
Сводка профиля пользователя: данные учётной записи, выбранные коды целей (`goals`), человекочитаемый список учебных целей (`learning_goals`, включая дневную цель) и настройки обучения (`preferences`).

```json
{
  "user": {
    "id": 1,
    "email": "user@mail.com",
    "name": "Иван",
    "role": "student",
    "is_blocked": false,
    "level": "B1",
    "created_at": "2026-10-15T10:00:00Z"
  },
  "goals": ["travel", "work"],
  "learning_goals": [
    "Путешествия",
    "Работа",
    "Ежедневно 30 мин"
  ],
  "preferences": {
    "daily_goal_minutes": 30,
    "weekly_goal_minutes": 30,
    "notifications": true,
    "difficulty": "adaptive",
    "language_variant": "US"
  }
}
```

### GET /api/me/dictionary/summary
Сводка личного словаря по статусам освоения (`new`, `learning`, `mastered`, `needs_review`), уровням CEFR и средним показателям забывчивости:

```json
{
  "total_words": 42,
  "by_status": {
    "new": 4,
    "learning": 20,
    "mastered": 12,
    "needs_review": 6
  },
  "by_level": {
    "A1": 15, "A2": 12, "B1": 10, "B2": 5, "C1": 0, "C2": 0
  },
  "due_for_review": 10,
  "average_retention": 0.8123,
  "average_forgetting_coefficient": 0.1877
}
```

Правила вычисления поля `status` у каждой карточки слова:
- `new` — слово ещё ни разу не отвечено верно (`correct_count = 0`);
- `needs_review` — ранее выученное слово забылось (`retention < 0.5`) или на него дан неверный ответ (`repetitions = 0`);
- `mastered` — не менее 3 последовательных верных повторений, `stability_days >= 12` и `retention >= 0.5`;
- `learning` — слово активно учится (`repetitions >= 1`, `retention >= 0.5`, но ещё не достигло `mastered`).

### GET /api/me/dictionary/review-queue
Очередь слов на повторение, отсортированных по убыванию коэффициента забывчивости (`forgetting_coefficient`, затем по давности `last_reviewed_at`). Параметры: `level` (`A1` или `A1,A2`), `topic_id` (`1` или `1,3`), `limit` (1–50, по умолчанию 10). Ответ: `{"items": [...], "total_due": 10}`.

### GET /api/me/dictionary/words
Постраничный список слов личного словаря. Параметры: `level` (`A1` или `A1,A2`), `status` (`new`, `learning`, `mastered`, `needs_review` — один или через запятую), `topic_id` (`1` или `1,3`), `needs_review` (`true` или `false`), `q` (поиск по слову, переводу, определению, примеру и заметке, до 100 символов), `limit` (1–100, по умолчанию 20), `offset`. При `needs_review=true` первыми идут слова, наиболее нуждающиеся в повторении.

### GET /api/me/dictionary/words/{id}
Карточка одного слова личного словаря. `404`, если слова нет или оно принадлежит другому пользователю.

### POST /api/me/dictionary/words
Добавить новое слово (ответ `201`) или обновить существующее как повторение (ответ `200`).

```json
{
  "word": "algorithm",
  "translation": "алгоритм",
  "definition": "a set of steps to solve a problem",
  "example_sentence": "An algorithm breaks a problem into clear steps.",
  "note": "часто встречается на собеседованиях",
  "level": "B1",
  "topic_id": 1,
  "is_correct": true
}
```

Поля `translation`, `definition`, `example_sentence`, `note`, `topic_id`, `is_correct` необязательны (`is_correct` по умолчанию `true`).

### PATCH /api/me/dictionary/words/{id}
Частичное редактирование карточки слова (`translation`, `definition`, `example_sentence`, `note`, `level`, `topic_id`). Нужно передать хотя бы одно поле; передача `null` или пустой строки очищает соответствующее необязательное поле (`level` не может быть `null`). Статистика повторений и забывчивость не сбрасываются. Ответ `200` с обновлённой карточкой.

### POST /api/me/dictionary/from-exercise
Извлечь целевые слова из задания модуля (`exercise_id`) или курса (`course_exercise_id`) и сохранить/обновить их в личном словаре. Извлекаются слова из `vocabulary_gap`, `vocabulary_context_choice`, `vocabulary_matching_translation`, `vocabulary_matching_definition` и поля `content.vocabulary` открытых вопросов; для чисто грамматических заданий возвращается пустой список.

```json
{
  "exercise_id": 12,
  "is_correct": true
}
```

Ответ `200`: `{"items": [...], "extracted_count": 1}`.

### POST /api/me/dictionary/words/{id}/review
Зафиксировать результат повторения слова (`{"is_correct": true}` или `false`) и пересчитать `stability_days`, `retention` и `forgetting_coefficient`. Ответ `200` с обновлённым словом, `404` если слова нет.

### DELETE /api/me/dictionary/words/{id}
Удалить слово из личного словаря. Ответ `204`, `404` если слова нет.
### GET /api/me/settings
Настройки обучения текущего пользователя:

```json
{
  "daily_goal_minutes": 30,
  "notifications": true,
  "difficulty": "adaptive",
  "language_variant": "US"
}
```

### PATCH /api/me/settings
Частичное обновление настроек обучения. Нужно передать хотя бы одно поле. Ответ `200` с актуальными настройками.

| Поле | Допустимые значения |
|---|---|
| `daily_goal_minutes` | `15`, `30`, `60`, `90` |
| `notifications` | `true` или `false` |
| `difficulty` | `"adaptive"`, `"easy"`, `"hard"` |
| `language_variant` | `"US"`, `"UK"` |

### GET /api/me/preferences
Цели изучения английского и недельная нагрузка:

```json
{
  "goals": ["travel", "work"],
  "weekly_goal_minutes": 30
}
```

### PATCH /api/me/preferences
Частичное обновление целей и недельной нагрузки. Нужно передать хотя бы одно поле. Повторы в `goals` убираются с сохранением порядка первого вхождения. Ответ `200` с актуальными предпочтениями.

| Поле | Допустимые значения |
|---|---|
| `goals` | непустой список из `"travel"`, `"work"`, `"study"`, `"everyday"`, `"exams"`, `"culture"` |
| `weekly_goal_minutes` | `15`, `30`, `60`, `90` |

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | тело не JSON, неизвестное поле, лишние данные после объекта |
| 401 `UNAUTHORIZED` | нет токена или учётная запись удалена |
| 403 `ACCOUNT_BLOCKED` | аккаунт заблокирован |
| 413 `REQUEST_TOO_LARGE` | тело больше 16 КиБ |
| 422 `INVALID_INPUT` | пустое тело `PATCH` или недопустимое значение поля |
| 500 `INTERNAL_ERROR` | внутренняя ошибка |

## Выбранные темы пользователя

Требуют `Authorization: Bearer <токен>`. Выбор нужен для программы обучения и фильтра по умолчанию в каталоге.
Пользователь определяется по токену. Формат ошибок как у остальных эндпоинтов.

Ответ обоих запросов:
```json
{
  "items": [
    {"id": 3, "slug": "travel", "name": "Путешествия", "position": 1},
    {"id": 1, "slug": "it", "name": "IT", "position": 2}
  ],
  "max_topics": 5
}
```

`position` задаёт приоритет (1 важнее всего) и всегда идёт подряд с 1. `max_topics` лимит выбора, его нужно брать из ответа, а не хардкодить.

### GET /api/me/topics
Выбранные темы по приоритету. Если пользователь ничего не выбирал, `items` пустой (это не ошибка): фронтенд показывает экран выбора.

### PUT /api/me/topics
Заменить выбор целиком. Порядок `topic_ids` это приоритет: первая тема важнее всех.

```json
{"topic_ids": [3, 1]}
```

Правила: от 1 до 5 тем, повторы игнорируются (остаётся первое вхождение), ID существующих тем. Повторный вызов с теми же данными безопасен. При ошибке прежний выбор не меняется.

| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | не JSON, неизвестное поле, неверные типы |
| 401 | нет токена или пользователь удалён |
| 403 `ACCOUNT_BLOCKED` | аккаунт заблокирован |
| 422 `INVALID_INPUT` | пустой список, больше 5 тем, неположительный ID |
| 422 `TOPIC_NOT_FOUND` | одной из тем нет |

Если администратор удалит тему, она пропадёт из выбора пользователя автоматически, остальные получат `position` без пропусков. Если выбор стал пустым, фронтенд должен снова предложить выбрать темы.

## Placement Test

Все запросы требуют `Authorization: Bearer <токен>` и работают с текущим пользователем. В ответ добавляется `Cache-Control: private, no-store`. Тест можно пройти только один раз: повторный старт, ответ или завершение возвращают `409 PLACEMENT_ALREADY_COMPLETED`. Формальное описание `status` и `finish` также лежит в [OpenAPI](be3/openapi.json).

Адаптивный тест стартует с уровня `B1` (`ability = 2.0`), содержит до 10 вопросов и корректирует сложность следующего вопроса по 1PL Rasch-модели (`A1`–`C2`). Вопросы берутся из стартового банка `placement_questions` (18 вопросов, по 3 на каждый уровень A1–C2, сидируется при миграции), а при исчерпании банка на нужном уровне дополнительно используются закрытые `single_choice` задания из `course_exercises`.

### GET /api/placement-test/status

Возвращает, пройден ли Placement Test текущим пользователем.

```json
{
  "completed": false,
  "level": null,
  "completed_at": null
}
```

Если тест пройден:

```json
{
  "completed": true,
  "level": "B1",
  "completed_at": "2026-12-20T12:00:00Z"
}
```

`level` равен `null`, пока тест не пройден. Поля `completed`, `level` и `completed_at` присутствуют всегда.

### POST /api/placement-test/start

Начинает новую адаптивную сессию (ответ `201`) или возвращает текущий неотвеченный вопрос незавершённой сессии (ответ `200`). `answer_key` и `explanation` в ответ не попадают.

```json
{
  "session_id": 1,
  "status": "in_progress",
  "step": 1,
  "total_questions": 10,
  "answered_count": 0,
  "completed": false,
  "question": {
    "id": 7,
    "source": "placement_bank",
    "level": "B1",
    "type": "grammar_tense",
    "instruction": "Выберите правильный вариант.",
    "question_text": "I ___ in this company since 2021.",
    "content": {
      "format": "single_choice",
      "options": [
        {"id": "c1", "text": "work"},
        {"id": "c2", "text": "worked"},
        {"id": "c3", "text": "have worked"},
        {"id": "c4", "text": "will work"}
      ]
    }
  }
}
```

### POST /api/placement-test/answer

Отправляет ответ на текущий вопрос адаптивной сессии:

```json
{
  "question_id": 7,
  "response": {
    "format": "single_choice",
    "choice_id": "c3"
  }
}
```

Сервер проверяет ответ, обновляет оценку способности и возвращает `200`:
- пока вопросы не закончились — объект сессии со следующим `question` (адаптированного уровня);
- после последнего вопроса — завершённый результат (`status: "completed"`, `completed: true`, `level`, `correct`, `total`, `completed_at`, `question: null`).

### POST /api/placement-test/finish

Завершает тест и сохраняет результат. Поддерживает два режима:

1. **Контракт OpenAPI (`answer_ids`)** — принимает ID проверенных ответов текущего пользователя из таблицы `answers`, по одному на каждый вопрос модуля теста:
```json
{
  "answer_ids": [930001, 930002, 930003]
}
```
2. **Досрочное завершение активной адаптивной сессии** — пустое тело или `{}` (требуется хотя бы один ответ в сессии).

Успешный ответ (`200`):

```json
{
  "completed": true,
  "level": "A2",
  "correct": 2,
  "total": 3,
  "completed_at": "2026-12-20T12:00:00Z"
}
```

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | тело не JSON, неизвестное поле, лишние данные после объекта |
| 401 `UNAUTHORIZED` | нет токена или пользователь удалён |
| 403 `ACCOUNT_BLOCKED` | аккаунт заблокирован |
| 404 `NOT_FOUND` | ответ из `answer_ids` не найден или принадлежит другому пользователю |
| 409 `PLACEMENT_ALREADY_COMPLETED` | пользователь уже завершил Placement Test |
| 409 `PLACEMENT_NOT_STARTED` | попытка отправить ответ или завершить не начатую адаптивную сессию |
| 413 `REQUEST_TOO_LARGE` | тело больше 16 КиБ |
| 422 `INVALID_INPUT` | неверный `question_id`, `response`, неполный набор `answer_ids` или непроверенный ответ |
| 503 `PLACEMENT_UNAVAILABLE` | в базе нет доступных вопросов для Placement Test |



## Курс: админ-API заданий

Доступно только роли `admin`: без токена 401, с токеном обычного пользователя 403. Формат ошибок и пагинации как у каталога. Задание самостоятельное: у него своя тема и свой уровень, а в модули оно собирается отдельно (админ-API модулей описан отдельно). Ответы содержат `answer_key` и `explanation`, поэтому эти маршруты нельзя использовать для показа заданий ученикам.

Объект задания:
```json
{
  "id": 7, "topic_id": 1, "level": "B1", "type": "grammar_tense",
  "instruction": "Выберите правильный вариант.",
  "question_text": "I ___ this database last year.",
  "content": {"format": "single_choice", "options": [
    {"id": "c1", "text": "created"}, {"id": "c2", "text": "have created"},
    {"id": "c3", "text": "create"}, {"id": "c4", "text": "will create"}]},
  "answer_key": {"correct_choice_id": "c1"},
  "explanation": "Last year означает Past Simple.",
  "modules_count": 1,
  "modules": [{"id": 3, "title": "Past Simple A1-A2"}],
  "created_at": "2026-11-26T10:00:00Z", "updated_at": "2026-11-26T10:00:00Z"
}
```

### GET /api/admin/course/exercises
Список, сначала новые. Элемент: `id`, `topic_id`, `level`, `type`, `question_text`, `modules_count`, `created_at`, `updated_at` (без содержимого, ключа и объяснения).

| Параметр | Значение |
|---|---|
| `topic_id` | один или несколько ID темы: `1` или `1,3` |
| `level` | один или несколько уровней: `B1` или `B1,B2` |
| `type` | один или несколько типов: `grammar_tense,grammar_brackets` |
| `q` | поиск по тексту вопроса, до 100 символов |
| `unused` | `true` только задания вне модулей, `false` только входящие хотя бы в один |
| `limit`, `offset` | постраничная выдача |

Условия объединяются через «и», несколько значений внутри одного параметра через «или».

### GET /api/admin/course/exercises/{id}
Полное задание (объект выше). 404, если нет.

### POST /api/admin/course/exercises
Создать задание. Ответ 201 с полным заданием. Тело: `topic_id`, `level`, `type`, `instruction`, `question_text`, `content`, `answer_key`, `explanation`. Неизвестные поля запрещены.

### PUT /api/admin/course/exercises/{id}
Полная замена: передаются все поля, как при создании (тип тоже можно сменить). Ответ 200. Если меняются `topic_id` или `level`, они должны подходить всем модулям, где лежит задание (тема входит в темы модуля, уровень в его диапазоне), иначе 409 `EXERCISE_MODULE_CONFLICT` и ничего не меняется. Правка текста, ключа и объяснения действует сразу во всех модулях.

### DELETE /api/admin/course/exercises/{id}
Ответ 204. Если задание входит в модули, 409 `EXERCISE_IN_USE`: сначала уберите его из модулей.

### Формат content и answer_key
Как у заданий BE3 ([шаблоны](exercise-templates.json), [примеры](exercise-examples.json)). ID вариантов, пар и слов (`c1`, `w1`, `r1`, `t1`) строит редактор. Сервер хранит порядок элементов как прислан. Лишние поля запрещены, `distractor_types` не поддерживается.

| Тип (`type`) | `content.format` | Правила |
|---|---|---|
| `vocabulary_gap`, `vocabulary_context_choice`, `grammar_brackets`, `grammar_tense` | `single_choice` | ровно 4 варианта с разными ID; `answer_key.correct_choice_id` один из ID |
| `vocabulary_matching_translation`, `vocabulary_matching_definition` | `matching` | 4–6 элементов слева и столько же справа; `answer_key.pairs` по одной паре на элемент, каждый ID ровно один раз |
| `grammar_word_order` | `word_order` | `source_text`, `target_language: "en"`, `word_bank` 2–40 слов; `answer_key.token_ids` 2–40 разных ID из банка (лишние слова допустимы), необязательный `correct_translation` |

### Ограничения длины
| Поле | Максимум (символов) |
|---|---|
| `instruction` | 300 |
| `question_text`, `source_text`, `correct_translation`, `reference_answer` | 1000 |
| `explanation` | 2000 |
| текст варианта, элемента пары, слова, критерия | 300 |
| `context` | 5000 |
| ID | 64 |

Все поля обязательны и непусты, кроме отмеченных «необязательный». Пробелы по краям обрезаются. Тело запроса не больше 256 КиБ.

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | тело не JSON, неизвестное поле, лишние данные после объекта |
| 400 `INVALID_ID`, `INVALID_QUERY` | неверный идентификатор или параметр фильтра |
| 404 `NOT_FOUND` | задания нет |
| 409 `EXERCISE_IN_USE` | удаление задания, которое входит в модули |
| 409 `EXERCISE_MODULE_CONFLICT` | новые тема или уровень не подходят модулям задания |
| 413 `REQUEST_TOO_LARGE` | тело больше 256 КиБ |
| 422 `INVALID_INPUT` | данные не прошли проверку (в `message` указано поле) |
| 422 `TOPIC_NOT_FOUND` | темы с таким `topic_id` нет |

Ответы 409 содержат список модулей, чтобы админ знал, где править:
```json
{"error": {"code": "EXERCISE_IN_USE", "message": "Задание входит в модули. Уберите его из модулей, затем удалите.",
           "modules": [{"id": 3, "title": "Past Simple A1-A2"}]}}
```

Тему, на которую ссылаются задания, удалить нельзя: `DELETE /api/admin/topics/{id}` вернёт 409 `TOPIC_IN_USE`.


## Курс: админ-API модулей

Доступно только роли `admin` (без токена 401, с токеном обычного пользователя 403). Формат ошибок и пагинации как у каталога. Модуль всегда сохраняется целиком одним запросом: название, диапазон уровней, темы и упорядоченный список заданий. Статусов у модуля нет. Сначала создаются задания ([админ-API заданий](#курс-админ-api-заданий)), затем из них собирается модуль.

Объект модуля:
```json
{
  "id": 3, "title": "Past Simple A1-A2",
  "level_from": "A1", "level_to": "A2",
  "topic_ids": [1, 2],
  "exercises_count": 2,
  "exercises": [
    {"id": 12, "topic_id": 1, "level": "A2", "type": "grammar_tense", "question_text": "I ___ it yesterday."},
    {"id": 7, "topic_id": 2, "level": "A1", "type": "vocabulary_gap", "question_text": "..."}
  ],
  "created_at": "2026-12-20T10:00:00Z", "updated_at": "2026-12-20T10:00:00Z"
}
```
Задания идут в порядке прохождения. Ключи ответов и объяснения здесь не возвращаются, их отдаёт только админ-API заданий.

### GET /api/admin/course/modules
Список, сначала новые. Элемент: `id`, `title`, `level_from`, `level_to`, `topic_ids`, `exercises_count`, `created_at`, `updated_at` (без списка заданий).

| Параметр | Значение |
|---|---|
| `topic_id` | один или несколько ID темы: `1` или `1,3` (модуль содержит любую из них) |
| `level` | один или несколько уровней: `B1` или `A2,B1` (диапазон модуля содержит любой из них) |
| `q` | поиск по названию, до 100 символов |
| `limit`, `offset` | постраничная выдача |

Условия объединяются через «и», значения внутри одного параметра через «или».

### GET /api/admin/course/modules/{id}
Полный модуль (объект выше). 404, если нет.

### POST /api/admin/course/modules
Создать модуль. Ответ 201 с полным модулем.

```json
{
  "title": "Past Simple A1-A2",
  "level_from": "A1", "level_to": "A2",
  "topic_ids": [1, 2],
  "exercise_ids": [12, 7]
}
```

### PUT /api/admin/course/modules/{id}
Полная замена: те же поля, что при создании. Старые темы и состав заменяются новыми, порядок `exercise_ids` становится порядком заданий. При любой ошибке модуль не меняется. Ответ 200.

### DELETE /api/admin/course/modules/{id}
Ответ 204. Модуль можно удалить всегда: его связи удаляются, сами задания и темы остаются.

### Правила
- `title` от 1 до 120 символов, пробелы по краям обрезаются.
- `level_from` и `level_to`: один уровень или два соседних (A1–A1, A1–A2, A2–B1 и так далее), `level_from` не выше `level_to`.
- `topic_ids`: от 1 до 3 существующих тем без повторов.
- `exercise_ids`: от 1 до 99 существующих заданий без повторов.
- Задание подходит модулю, если его тема входит в `topic_ids`, а уровень в диапазон `level_from`–`level_to`. Задание можно включать в несколько модулей.
- Тело запроса не больше 64 КиБ, неизвестные поля запрещены.

### Ошибки
| Код | Когда |
|---|---|
| 400 `INVALID_JSON` | тело не JSON, неизвестное поле, лишние данные после объекта |
| 400 `INVALID_ID`, `INVALID_QUERY` | неверный идентификатор или параметр фильтра |
| 404 `NOT_FOUND` | модуля нет |
| 413 `REQUEST_TOO_LARGE` | тело больше 64 КиБ |
| 422 `INVALID_INPUT` | данные не прошли проверку (в `message` указано поле) |
| 422 `TOPIC_NOT_FOUND` | одной из тем нет |
| 422 `EXERCISE_NOT_FOUND` | некоторых заданий нет, их ID в `exercise_ids` |
| 422 `EXERCISE_INCOMPATIBLE` | тема или уровень заданий не подходят модулю, в `exercises` список `{id, reason}`, где `reason` равен `topic`, `level` или `topic_and_level` |

Примеры:
```json
{"error": {"code": "EXERCISE_NOT_FOUND", "message": "Некоторых заданий не существует.", "exercise_ids": [999]}}
{"error": {"code": "EXERCISE_INCOMPATIBLE", "message": "Тема или уровень некоторых заданий не подходят модулю.",
           "exercises": [{"id": 7, "reason": "level"}, {"id": 9, "reason": "topic_and_level"}]}}
```

Тему, входящую в модуль, удалить нельзя: `DELETE /api/admin/topics/{id}` вернёт 409 `TOPIC_IN_USE`. Задание, входящее в модуль, удалить нельзя: `DELETE /api/admin/course/exercises/{id}` вернёт 409 `EXERCISE_IN_USE` со списком модулей.


## Программа обучения и прохождение

Все маршруты требуют `Authorization: Bearer <токен>`. Программа создаётся по кнопке и хранится как снимок до перегенерации: смена уровня или тем, а также новые модули админа в ней не отражаются. Содержимое модулей остаётся живым: правки заданий админом ученик видит сразу, удалённый админом модуль пропадает из программы. «Урок» равен модулю из программы: `lesson.id` совпадает с `module.id`. Открытые типы заданий в курсе не поддерживаются.

### GET /api/me/program
```json
{
  "from_level": "B1", "to_level": "B2", "progress_percent": 40,
  "generated_at": "2026-12-20T10:00:00Z",
  "units": [
    {"id": 3, "position": 1, "title": "Past Simple A1-A2", "status": "in_progress",
     "completed_lessons": 2, "total_lessons": 5, "lesson_id": 3}
  ]
}
```
`status`: `done`, `in_progress` (первый непройденный модуль) или `locked` (сервер не запрещает открыть и его). Несмотря на названия `completed_lessons` и `total_lessons`, в них число выполненных и всех **заданий** модуля. `progress_percent` считается по заданиям всей программы. Если программу ещё не генерировали, `generated_at: null`, `units: []`, `from_level` равен уровню пользователя. Если подходящих модулей нет, `generated_at` заполнен, а `units` пуст.

### POST /api/me/program
Без тела. Создаёт программу заново и возвращает её в том же формате (200). В программу попадает до 10 модулей, диапазон уровней которых включает уровень пользователя или следующий, и хотя бы одна тема которых выбрана пользователем (если тем нет, фильтра по темам нет). Порядок: приоритет темы, затем уровень, затем ID. Уже пройденные модули пропускаются, история попыток остаётся.

### GET /api/lessons и GET /api/lessons/{lesson_id}
Список (с `limit` и `offset`, ответ `items`, `limit`, `offset`, `has_more`) и один урок из программы пользователя:
```json
{"id": 3, "title": "Past Simple A1-A2", "topic_id": 1, "topic_name": "Путешествия",
 "difficulty": "A1", "module_id": 3, "question_count": 5, "theory": [], "vocabulary": []}
```
`topic_id` и `topic_name`: тема модуля с наименьшим ID, `difficulty` равна `level_from`. `theory` и `vocabulary` есть только в детальном ответе и всегда пусты: у модулей курса нет теории и словаря.

### GET /api/lessons/{lesson_id}/exercises
Формат как у `GET /api/modules/{id}/exercises` (BE3): `items`, `limit`, `offset`, `has_more`, параметры `limit` (1–100, по умолчанию 20) и `offset`. Элемент: `id`, `module_id`, `position`, `type`, `instruction`, `question_text`, `content`, `level`, `topic_id`. Без `answer_key` и `explanation`; варианты, правая колонка сопоставления и банк слов перемешаны при каждом запросе.

### POST /api/lessons/{lesson_id}/exercises/{exercise_id}/answers
Тело: `{"response": {...}}`. Формат `response` зависит от `content.format`: `{"format":"single_choice","choice_id":"c1"}`, `{"format":"matching","pairs":[{"left_id":"w1","right_id":"r2"}]}`, `{"format":"word_order","token_ids":["t1","t2"]}`. Ответ проверяется сразу, каждая отправка сохраняется как попытка. Ответ 201:
```json
{"id": 15, "exercise_id": 7, "response": {"format": "single_choice", "choice_id": "c1"},
 "status": "checked", "score": 1, "is_correct": true, "feedback": "Объяснение задания.",
 "error": null, "created_at": "2026-12-20T10:05:00Z", "checked_at": "2026-12-20T10:05:00Z"}
```
Модуль пройден, когда на каждое его задание есть хотя бы одна попытка. Порога зачёта нет.

### Ошибки
| Код | Когда |
|---|---|
| 401 | нет или неверный токен |
| 409 `PLACEMENT_REQUIRED` | у пользователя нет уровня (`GET` и `POST /api/me/program`): фронтенд ведёт на `/placement-test` |
| 404 `NOT_FOUND` | модуля нет в программе пользователя или задания нет в модуле |
| 422 `INVALID_INPUT` | нет `response`, формат не совпадает с заданием, неизвестные элементы, неполные пары |
