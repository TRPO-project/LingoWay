# Как устроен сервер LingoWay

Если известен адрес запроса, начните с [карты маршрутов](#карта-маршрутов). Если нужно разобраться в данных, сначала определите, с каким видом задания вы работаете. В LingoWay несколько наборов заданий, и у каждого собственная история ответов.

Быстрые ссылки для разработчика — [запуск](#запуск-и-остановка), [схема и миграции](#схема-и-миграции), [где менять поведение](#где-менять-поведение), [тесты](#как-проверить-изменение), [диагностика](#диагностика-по-симптомам).

| Сценарий | Откуда берётся задание | Где искать результат |
|---|---|---|
| [Входной тест](#входной-тест) | Банк `placement_questions` и вопросы курса с выбором одного варианта | Шаги в `placement_session_answers`, итог в `placement_sessions` и `users.level` |
| [Урок программы](#программа-и-уроки) | Задания из `course_exercises`, связанные с `course_modules` | Каждая попытка в `course_exercise_attempts` |
| [Задание дня](#задание-дня) | Копии карточек словаря, заданий курса и вопросов теста в `daily_task_items` | Ответ в строке пункта, счётчики в `daily_tasks` |
| [Упражнения по тексту](#упражнения-по-тексту) | Материал из `materials`, сгенерированный модуль в `modules`, задания в `exercises` | Разбор в ответе `POST /api/modules/:module_id/results`. Для вошедшего ученика попытка также сохраняется в `answers` |

Например, у урока и сгенерированного модуля может оказаться одинаковый числовой ID. Запрос `GET /api/lessons/12` ищет модуль курса № 12 в программе вошедшего ученика. Запрос `GET /api/modules/12` ищет модуль № 12, созданный по тексту. Совпадение ID ничего не говорит о связи этих записей.

См. также [запуск проекта](../README.md), [описание HTTP-контрактов](CONTRACTS.md), [базу данных](DATABASE.md) и [подробный разбор ИИ-генерации](LLM_MATERIALS.md).

## Запуск и остановка

Точка входа — [`backend/cmd/main.go`](../backend/cmd/main.go). Функция `main` выводит ошибку и завершает процесс, если `run` не смогла запустить приложение. Дальше все пути к пакетам указаны относительно [`backend/internal/`](../backend/internal/).

1. [`config/config.go`](../backend/internal/config/config.go) читает переменные окружения, затем заполняет недостающие значения из `.env` и `../.env` относительно текущей директории. Обязательны `DATABASE_URL` и `JWT_SECRET`. По умолчанию порт равен `8080`. [`config/llm.go`](../backend/internal/config/llm.go) проверяет адрес, модель, ключи, таймаут и число попыток обращения к модели. Настройки читаются при запуске.
2. [`database/open.go`](../backend/internal/database/open.go) создаёт пул соединений pgx, выставляет схему `public`, подключает GORM и вызывает `PingContext`. Ошибка соединения останавливает запуск до открытия порта.
3. При `DB_AUTO_MIGRATE=true` [`database/migrate.go`](../backend/internal/database/migrate.go) подготавливает таблицы, ограничения и начальные данные в транзакции. При отключённой миграции приложение ожидает уже готовую схему. [Подробнее о миграциях](#схема-и-миграции).
4. `run` передаёт общий `ChatCompletionClient` сервисам материалов и генерации. Если заданы `LLM_API_KEYS`, он запускает фоновые обработчики очереди. Без ключей остаются доступны обычные уроки, предварительное извлечение текста и чтение существующих материалов. Проверка настроек клиента при старте не гарантирует, что провайдер примет ключ.
5. [`httpapi/router.go`](../backend/internal/httpapi/router.go) создаёт Gin-роутер. `mocks.Wrap` при необходимости добавляет [демонстрационные данные](#режим-разработки-с-моками). Затем HTTP-сервер начинает слушать порт. `GET /api/health` отвечает `{"status":"ok"}` и показывает доступность HTTP-процесса. Запросов к PostgreSQL и модели в этом обработчике нет.
6. По сигналу остановки отменяется общий контекст. Сервер даёт активным HTTP-запросам до 10 секунд на завершение, дожидается остановки фоновых обработчиков и закрывает пул БД. Незавершённую работу можно забрать из очереди после истечения аренды.

## Карта маршрутов

У всех путей в таблицах общий префикс `/api`. Запись `:id` обозначает параметр пути. Внутри Gin-групп пути складываются. Например, `protected.Group("/me/program")` и `program.POST("")` дают `POST /api/me/program`.

### Вход и личный кабинет

| Метод и путь | Обработчик | Что проверяет или меняет |
|---|---|---|
| `POST /auth/register`, `POST /auth/login` | [`auth.go`](../backend/internal/httpapi/auth.go) | Создаёт студента или проверяет пароль, возвращает токен и пользователя |
| `GET /me`, `GET /me/profile` | [`profile_handlers.go`](../backend/internal/httpapi/profile_handlers.go) | Читает учётную запись или сводку с настройками и целями |
| `GET`, `PATCH` для `/me/settings` и `/me/preferences` | [`profile_handlers.go`](../backend/internal/httpapi/profile_handlers.go) | Меняет выбранные поля профиля |
| `GET /topics`, `GET /catalog/materials`, `GET /catalog/materials/:id` | [`catalog_handlers.go`](../backend/internal/httpapi/catalog_handlers.go) | Темы, фильтры, список материалов и полная карточка |
| `PUT`, `DELETE /catalog/materials/:id/favorite` | [`catalog_handlers.go`](../backend/internal/httpapi/catalog_handlers.go) | Ставит или снимает отметку избранного для текущего пользователя |
| `GET`, `PUT /me/topics` | [`user_topics_handlers.go`](../backend/internal/httpapi/user_topics_handlers.go) | Читает или полностью заменяет приоритетный список тем |

Регистрация и вход открыты. Для остальных маршрутов этой таблицы, обучения и администрирования клиент передаёт заголовок `Authorization: Bearer <token>`.

- [`httpapi/auth.go`](../backend/internal/httpapi/auth.go) приводит email к нижнему регистру и использует bcrypt для хранения и проверки пароля. [`auth/jwt.go`](../backend/internal/auth/jwt.go) подписывает токен с ID и ролью пользователя на 24 часа. Задайте собственный `JWT_SECRET` в окружении сервера.
- [`middleware/auth.go`](../backend/internal/middleware/auth.go) разбирает заголовок, проверяет JWT и помещает данные токена в контекст Gin. [`middleware/active_user.go`](../backend/internal/middleware/active_user.go) перечитывает роль и блокировку из `users` на каждом защищённом запросе. Удалённая учётная запись даёт `401`, заблокированная — `403`. Изменение роли действует со следующего запроса.
- В обработчике `currentUserID(c)` извлекает ID из проверенного контекста. Сервис получает этот ID отдельно от полей запроса и использует его в условиях выборки. Авторизация на уровне маршрута и проверка права на конкретную запись нужны обе.

### Обучение

| Метод и путь | Обработчик | Сервис |
|---|---|---|
| `GET /placement-test/status`, `POST` на `/placement-test/start`, `/placement-test/answer`, `/placement-test/finish` | [`placement_handlers.go`](../backend/internal/httpapi/placement_handlers.go) | [`placement/service.go`](../backend/internal/placement/service.go) |
| `GET`, `POST /me/program` | [`program_handlers.go`](../backend/internal/httpapi/program_handlers.go) | `ProgramService.Get` и `Generate` |
| `GET /lessons`, `GET /lessons/:lesson_id`, `GET /lessons/:lesson_id/exercises` | [`program_handlers.go`](../backend/internal/httpapi/program_handlers.go) | [`course/program_service.go`](../backend/internal/course/program_service.go) |
| `POST /lessons/:lesson_id/exercises/:exercise_id/answers` | [`program_handlers.go`](../backend/internal/httpapi/program_handlers.go) | `ProgramService.SubmitAnswer` и [`course.CheckAnswer`](../backend/internal/course/answer_check.go) |
| `GET /me/progress`, `GET /me/dictionary/summary`, `GET /me/dictionary/review-queue` | [`progress_handlers.go`](../backend/internal/httpapi/progress_handlers.go) | [`progress/service.go`](../backend/internal/progress/service.go) |
| `GET`, `POST /me/dictionary/words`, `GET`, `PATCH`, `DELETE /me/dictionary/words/:id` | [`progress_handlers.go`](../backend/internal/httpapi/progress_handlers.go) | Чтение, добавление, правка и удаление слов |
| `POST /me/dictionary/words/:id/review`, `POST /me/dictionary/from-exercise` | [`progress_handlers.go`](../backend/internal/httpapi/progress_handlers.go) | Повторение и извлечение слов из задания |
| `GET /me/daily-task`, `POST /me/daily-task/items/:id/answer`, `GET /me/daily-task/history` | [`daily_task_handlers.go`](../backend/internal/httpapi/daily_task_handlers.go) | [`daily/service.go`](../backend/internal/daily/service.go) |
| `GET /me/dashboard` | [`dashboard_handlers.go`](../backend/internal/httpapi/dashboard_handlers.go) | [`dashboard/service.go`](../backend/internal/dashboard/service.go) |

### Администрирование

Группа `/api/admin` дополнительно применяет `RequireRole(users.RoleAdmin)`. Маршрут `GET /api/admin/dashboard` возвращает статическое сообщение. Сводку ученика формирует `GET /api/me/dashboard`.

| Путь с префиксом `/api/admin` | Где искать | Правила |
|---|---|---|
| `/users`, `/users/:id` | [`admin_users_handlers.go`](../backend/internal/httpapi/admin_users_handlers.go), [`admin/users.go`](../backend/internal/admin/users.go) | `GET` для списка и карточки. `PATCH` меняет роль или блокировку. Нельзя менять себя и оставлять систему без активного администратора. Права проверяются повторно в транзакции после блокировки строк администраторов |
| `/topics`, `/topics/:id` | [`admin_topics_handlers.go`](../backend/internal/httpapi/admin_topics_handlers.go), [`admin/topics.go`](../backend/internal/admin/topics.go) | `POST` создаёт тему, `PATCH` меняет имя, `DELETE` учитывает внешние ключи. Короткий строковый идентификатор `slug` сохраняется при переименовании |
| `/catalog/materials`, `/catalog/materials/:id` | [`catalog_admin_handlers.go`](../backend/internal/httpapi/catalog_admin_handlers.go), [`catalog/admin.go`](../backend/internal/catalog/admin.go) | Список, карточка и редактирование текстов и ссылок каталога |
| `/course/exercises`, `/course/exercises/:id` | [`admin_course_handlers.go`](../backend/internal/httpapi/admin_course_handlers.go), [`course/exercise_service.go`](../backend/internal/course/exercise_service.go) | Управление заданиями, включая закрытые от ученика ключи |
| `/course/modules`, `/course/modules/:id` | [`admin_course_module_handlers.go`](../backend/internal/httpapi/admin_course_module_handlers.go), [`course/module_service.go`](../backend/internal/course/module_service.go) | Состав, порядок заданий, уровни и темы модуля |

Последние три группы поддерживают `GET` и `POST` для коллекции, `GET`, `PUT` и `DELETE` для записи по ID. `PUT` полностью заменяет данные. [`models/users/enums.go`](../backend/internal/models/users/enums.go) также описывает роль `teacher`. Административный `PATCH` разрешает назначать только `admin` и `student`.

## Путь запроса на примере урока

Допустим, для урока № 12 ученик получил задание № 37 с вариантом `c2`. Он отправляет `POST /api/lessons/12/exercises/37/answers` с токеном и заголовком `Content-Type: application/json`.

```json
{
  "response": {
    "format": "single_choice",
    "choice_id": "c2"
  }
}
```

1. `registerProgramRoutes` связывает путь с `programHTTPHandler.submitAnswer`. После проверки пользователя обработчик разбирает оба ID и тело запроса, передаёт `c.Request.Context()`, ID и `response` в сервис.
2. `ProgramService.requireLesson` проверяет связь пользователя с модулем в `user_program_modules`. Затем `SubmitAnswer` ищет задание через `course_module_exercises`. Чужой урок или задание из другого модуля даёт `404`.
3. `course.CheckAnswer` сверяет формат и наличие `c2` среди вариантов. Несуществующий вариант даёт `422` без записи попытки. Если вариант существует, но выбран ошибочно, результатом будет `is_correct=false`.
4. Сервис записывает `CourseExerciseAttempt` и вызывает `progress.RecordExerciseResult` в той же транзакции. Для задания на лексику это обновляет личный словарь. Обработчик отвечает `201` с ID попытки, полями `score`, `feedback` и временем проверки. Повторный запрос запишет ещё одну попытку.
5. Следующее чтение программы пересчитает прогресс по наличию попыток. Для каждого задания учитывается максимум одна выполненная позиция, независимо от количества попыток и их правильности.

### Общие функции HTTP

- [`catalog_handlers.go`](../backend/internal/httpapi/catalog_handlers.go) содержит `currentUserID`, `privateNoStore`, `parsePagination`, `splitQueryValues` и `catalogPage`. Стандартная страница содержит `items`, `limit`, `offset` и `has_more`. По умолчанию `limit=20`, максимум 100. Сервис или обработчик выбирает дополнительную строку, чтобы определить `has_more`.
- [`admin_users_handlers.go`](../backend/internal/httpapi/admin_users_handlers.go) содержит общий `decodeStrictJSON`. Он ограничивает размер тела и отклоняет неизвестные поля структуры и дополнительное значение JSON. Вложенное поле типа `json.RawMessage`, например `response`, разбирается отдельно по правилам задания.
- [`json_requests.go`](../backend/internal/httpapi/json_requests.go) проверяет для ИИ-маршрутов также MIME-тип и UTF-8. [`material_http_responses.go`](../backend/internal/httpapi/material_http_responses.go) содержит общий `writeAPIError`. Большинство обработчиков возвращает `{"error":{"code":"…","message":"…"}}`. При входе и проверке токена встречается строковое поле `error`.
- Для изменения формы ответа ищите соответствующую структуру с JSON-тегами и функцию `new…Response` в файле обработчика. Сервисная структура описывает данные для приложения, а объект HTTP-ответа определяет, что увидит клиент. Так можно отдать ученику варианты без ключа, а администратору показать задание целиком.

## Профиль, темы и каталог

[`profile/service.go`](../backend/internal/profile/service.go) собирает данные из [`users`](../backend/internal/models/users/user.go) и [`user_profiles`](../backend/internal/models/users/profile.go). Для нового пользователя `GetAccount` возвращает `level=null`, а `loadProfileData` подставляет настройки по умолчанию. При первом сохранении `saveProfileRow` создаёт профиль. Следующие записи обновляют ту же строку. `loadForUpdate` блокирует пользователя на время транзакции, чтобы одновременные изменения двух разделов сохранились вместе.

| Что выбирает ученик | Куда записывается | Где применяется |
|---|---|---|
| Дневная цель, уведомления, сложность и вариант английского | `PATCH /api/me/settings` → `user_profiles` | `GetProfile` формирует сводку. Дневная цель участвует в подборе действий на сегодня |
| Цели обучения и недельная нагрузка | `PATCH /api/me/preferences` → `user_profiles.goals`, `weekly_goal_minutes` | `BuildLearningGoals` даёт подписи для профиля. Недельная цель задаёт знаменатель для расчёта темпа |
| Темы в порядке предпочтения | `PUT /api/me/topics` → [`user_topics`](../backend/internal/models/topics/user_topic.go) | Отбор модулей при сборке программы и вопросов в задании дня |

Дневная и недельная цели задаются отдельно, допустимы 15, 30, 60 и 90 минут. В [`catalog/user_topics.go`](../backend/internal/catalog/user_topics.go) функция `SetSelectedTopics` удаляет повторы, сохраняя порядок первого вхождения, проверяет существование от одной до пяти тем и заменяет весь список в транзакции. Приоритет хранится в `position`. Чтобы применить новые приоритеты к уже собранной программе, вызовите `POST /api/me/program`.

[`catalog/service.go`](../backend/internal/catalog/service.go) читает [темы](../backend/internal/models/topics/topic.go) и [материалы каталога](../backend/internal/models/topics/catalog_material.go). Запрос `GET /api/catalog/materials?level=A2,B1&favorite=true&q=train` ищет в избранном заголовки со словом или частью слова `train` на одном из двух уровней. Список содержит краткие сведения. Для полного текста нужен запрос карточки по ID. Избранное хранится в `catalog_material_favorites` и поддерживает повторные операции добавления и снятия отметки.

При редактировании `MaterialInput.Normalize` требует либо `type=text` и `body`, либо `type=link` и `url` с HTTP(S). Каталог хранит до 100 000 символов текста. Для генерации клиент передаёт текст отдельным запросом с собственным ограничением длины. Сервер не скачивает содержимое ссылки при открытии карточки.

## Входной тест

[`placement/service.go`](../backend/internal/placement/service.go) отвечает за состояние теста, [`placement/adaptive.go`](../backend/internal/placement/adaptive.go) — за оценку уровня и проверку варианта ответа. Таблицы описаны в [`models/topics/placement.go`](../backend/internal/models/topics/placement.go).

1. `GetStatus` читает состояние по ID пользователя. `StartOrResume` создаёт сессию или возвращает её текущий вопрос. Новая сессия даёт `201`, возобновление — `200`. На одного пользователя приходится одна сессия, поэтому перезагрузка страницы не сбрасывает тест.
2. Оценка начинается с B1, цель — десять вопросов. `pickNextQuestionTx` обходит уровни от ближайшего к текущей оценке. На каждом уровне сначала смотрит активные вопросы банка, затем подходящие вопросы курса. Уже использованные исключаются по источнику и ID.
3. `SubmitAnswer` сверяет `question_id` с текущим вопросом, проверяет формат `single_choice` и `choice_id`. Функция `NextAbility` учитывает сложность вопроса, результат и номер шага. Чем дальше проходит ученик, тем меньше вес одного ответа. Сервис сохраняет шаг и выдаёт следующий вопрос.
4. Когда целевое число достигнуто или вопросы закончились, сервис сохраняет результат сессии и `users.level` в одной транзакции. Клиент получает `completed=true`. Попытка снова начать завершённый тест даёт `409 PLACEMENT_ALREADY_COMPLETED`.

`POST /api/placement-test/finish` поддерживает два сценария.

- Пустое тело или `{}` вызывает `FinishAdaptiveSession`. Активную сессию можно завершить досрочно после хотя бы одного ответа. До старта сервер ответит `409 PLACEMENT_NOT_STARTED`, до первого ответа в начатой сессии — `422 INVALID_INPUT`.
- Поле `answer_ids` вызывает `FinishWithAnswerIDs` для совместимости со старым тестом. Массив принимает от 1 до 30 уникальных положительных ID строк `answers` текущего пользователя. На каждое упражнение одного системного модуля требуется ровно один ответ со статусом `checked`. У модуля обязательны `visibility=public`, `status=ready`, `created_by_user_id IS NULL` и `material_id IS NULL`. У шагов адаптивной сессии и попыток курса отдельные таблицы и собственные ID. Чужой ответ или ответ на упражнение из личного материала вернёт `404`. Неполный комплект, повтор ID или несколько ответов на одно упражнение дадут `422`.

## Программа и уроки

### Как модуль попадает в курс

В [`models/topics/course.go`](../backend/internal/models/topics/course.go) определены четыре модели. Администратор создаёт задания в `course_exercises`, объединяет их в `course_modules`, указывает темы через `course_module_topics` и порядок заданий через `course_module_exercises.position`. Одно задание может входить в несколько модулей.

- [`course/exercise_input.go`](../backend/internal/course/exercise_input.go) связывает семь типов заданий с тремя форматами ответа через `formatByType`. `ExerciseInput.Normalize` проверяет поля, уникальность ID элементов и соответствие ключа вариантам на копии задания. Поля `content` и `answer_key` должны содержать по одному JSON-объекту. При ошибке исходные данные остаются прежними, поэтому можно исправить ключ и повторить проверку.
- [`course/module_input.go`](../backend/internal/course/module_input.go) определяет ограничения модуля. Заголовок занимает до 120 символов, допустимы один уровень или два соседних, от одной до трёх тем и от одного до 99 заданий без повторов.
- [`course/module_service.go`](../backend/internal/course/module_service.go) в `saveModuleLinks` проверяет существование и совместимость заданий с темами и уровнями модуля, затем сохраняет связи в транзакции. [`course/exercise_service.go`](../backend/internal/course/exercise_service.go) при изменении темы или уровня задания проверяет все использующие его модули. Пока есть связи с модулями, удалить задание нельзя.

### Как формируется программа ученика

[`course/program_service.go`](../backend/internal/course/program_service.go) собирает программу из существующих модулей средствами SQL. Запросов к модели ИИ для этого нет.

- `Generate` блокирует строку пользователя, читает уровень и по порядку предпочтения подбирает до десяти модулей. Диапазон модуля должен пересекаться с текущим или следующим уровнем ученика. При наличии выбранных тем нужна хотя бы одна общая тема. В модуле должно остаться минимум одно задание без попытки.
- В [`user_programs` и `user_program_modules`](../backend/internal/models/topics/user_program.go) сохраняются уровень, время, список ID и порядок модулей. Повторная сборка заменяет список и сохраняет историю попыток. Содержание заданий считывается из текущих записей курса.
- `Get` отвечает `409 PLACEMENT_REQUIRED`, если у ученика нет уровня. При наличии уровня и пустом списке различайте два случая. Значение `generated_at=null` означает, что программы ещё не было. Наличие даты при пустом списке означает, что в сохранённой программе нет модулей.
- `getProgram` присваивает завершённым модулям `done`, первому незавершённому — `in_progress`, следующим незавершённым — `locked`. В HTTP-ответе `completed_lessons` и `total_lessons` считают задания внутри модуля. Права на чтение и отправку ответа проверяются по принадлежности к программе. Статус `locked` служит подсказкой интерфейсу.

### Что отправлять в ответе

`ListLessonExercises` выдаёт задания в порядке прохождения. `shuffleContent` перемешивает варианты, правую колонку пар и банк слов перед отправкой. Используйте ID из текущего `content`, даже если порядок отображения меняется.

| Формат `response.format` | Поле с ответом | Что проверяет [`course/answer_check.go`](../backend/internal/course/answer_check.go) |
|---|---|---|
| `single_choice` | `choice_id` | Вариант входит в список и совпадает с `correct_choice_id` |
| `matching` | `pairs` из `left_id` и `right_id` | Все элементы использованы по одному разу, соответствия совпадают с ключом, порядок пар неважен |
| `word_order` | `token_ids` | Все ID взяты из банка без повторов, последовательность совпадает с ключом |

Открытые вопросы с `free_text` доступны в [модулях по тексту](#упражнения-по-тексту). При расширении форматов сверяйтесь с [примерами заданий](exercise-examples.json).

## Словарь и прогресс

[`progress/service.go`](../backend/internal/progress/service.go) читает и обновляет [`user_dictionary_words`](../backend/internal/models/users/dictionary.go). Ключ слова составляют пользователь и `normalized_word`. При нормализации лишние пробелы убираются, а регистр приводится к нижнему. Повторное сохранение того же слова обновляет статистику. Если нужно только поправить перевод, пример или заметку, отправьте `PATCH`. Флаги `…Set` в `WordPatch` позволяют отличить пропущенное поле от явного `null`.

[`progress/extractor.go`](../backend/internal/progress/extractor.go) извлекает лексику по типу упражнения. В лексическом задании с выбором это текст правильного варианта, в сопоставлении — слова из левой колонки с переводами или определениями, в открытом вопросе — список `vocabulary`. Для грамматики список пуст. В `POST /api/me/dictionary/from-exercise` передайте `is_correct` и один ID, `exercise_id` для `exercises` или `course_exercise_id` для `course_exercises`. Для `exercises` сервис проверяет готовность модуля и право пользователя на него.

После отправки ответа по обычному уроку и после проверки личного ИИ-модуля сервер сам обновляет слова из проверенных заданий. Дополнительный вызов `from-exercise` для того же результата засчитает ещё одно повторение.

| Показатель | Как его читать |
|---|---|
| Сохранность слова | [`progress/forgetting.go`](../backend/internal/progress/forgetting.go) вычисляет `R = exp(-t / stability_days)`, где `t` — время в днях с последнего повторения. При нуле последовательных верных ответов сохранность равна нулю |
| Очередь повторения | Слово попадает в неё при `R < 0.5`. Первые позиции занимают самые забытые слова. При равной сохранности выше стоит слово с более давним повторением, затем с меньшим ID. После первого правильного ответа начальная устойчивость равна 3 дням. Порог будет достигнут примерно через 2,08 дня. Ошибка сбрасывает серию и сразу возвращает слово в очередь |
| Статус слова | [`progress/dictionary.go`](../backend/internal/progress/dictionary.go) различает `new`, `learning`, `needs_review` и `mastered`. У слова без верных ответов статус `new`, при этом оно уже может требовать повторения |
| Прогресс по CEFR | `CalculateLevelProgress` суммирует текущую сохранность слов и делит её на целевое число слов соответствующего перехода. Уровни C1 и C2 входят в последний переход. Этот расчёт не меняет `users.level` |

Если меняете порог повторения, проверьте одновременно `ComputeMemoryState`, `ListDictionary`, `applyStatusFilter` и `GetReviewQueue`. Фильтрация в PostgreSQL использует условие с `math.Ln2`, соответствующее порогу 0,5.

## Задание дня

Первый `GET /api/me/daily-task` за сутки UTC может записать данные. [`daily/service.go`](../backend/internal/daily/service.go) в `GetOrCreateToday` блокирует строку пользователя и проверяет пару `user_id`, `task_date`. Уже созданное задание возвращается вместе с ответами. Для нового `buildDailyItemsTx` подбирает до пяти пунктов.

1. [`daily/cards.go`](../backend/internal/daily/cards.go) отбирает из словаря слова для повторения и слова с коэффициентом забывания от 0,25. Это более ранний порог, чем у обычной очереди повторения. Если есть перевод или определение, ученик выбирает вариант. В остальных случаях он отмечает `remembered` в карточке `word_recall`.
2. Свободные позиции заполняют задания курса с учётом интересов и уровня. Сначала сервис старается исключить недавно встречавшиеся упражнения. Если заданий не хватает, он обращается к банку входного теста.
3. Сервис сохраняет [`daily_tasks` и `daily_task_items`](../backend/internal/models/topics/daily_task.go). Текст, варианты, ключ и пояснение копируются в пункт. Последующая правка исходного упражнения не меняет уже показанное задание.

`SubmitItemAnswer` принимает **ID пункта дня**. Ответ и счётчики дня записываются вместе. Повторная отправка того же пункта даёт `409 ITEM_ALREADY_ANSWERED`. Состояние меняется от `pending` через `in_progress` к `completed`. Пояснение доступно после ответа.

Для карточки словаря повторение синхронизируется в той же транзакции. Для упражнения курса сервис пытается записать извлечённые слова после фиксации ответа. Если этот шаг завершился ошибкой, сам ответ сохраняется. Ищите в логах `daily task record course words`. Ответ на задание дня не закрывает позицию в программе.

## Главный экран

[`dashboard/service.go`](../backend/internal/dashboard/service.go) собирает `GetOverview` на момент запроса. `loadActivityTimestamps` объединяет время попыток курса, записей `answers`, последних повторений слов, ответов на входной тест и пунктов дня. `loadContinueLearning` находит первый незавершённый модуль по тому же правилу наличия попыток, что и программа.

[`dashboard/metrics.go`](../backend/internal/dashboard/metrics.go) содержит расчёты без доступа к БД. Сутки отсчитываются по UTC, неделя начинается в понедельник. Серия сохраняется до конца сегодняшнего дня, если вчера были занятия. Время учёбы приблизительное. `EstimateMinutes` отводит две минуты на начало занятия и прибавляет фактические промежутки между событиями до десяти минут. Более длинная пауза начинает следующее занятие.

Недельный процент на главной странице показывает долю выполненной цели в минутах. Процент программы показывает долю заданий с попытками. Процент перехода CEFR учитывает сохранность слов. Эти три значения могут меняться независимо друг от друга.

## Упражнения по тексту

Точка входа — группа `materialAPI` в [`router.go`](../backend/internal/httpapi/router.go). Функция `withCredentials` выбирает режим по наличию заголовка `Authorization`. [`shared_material_owner.go`](../backend/internal/materials/shared_material_owner.go) передаёт проверенный ID через контекст запроса и добавляет к запросам БД условие по владельцу.

| Как отправлен запрос | Доступ и сохранение |
|---|---|
| С действующим JWT | Материал, очередь и модуль связаны с текущим пользователем. Доступны его собственные записи. Чужой ID даёт `404` |
| Без заголовка | У всех гостей один технический владелец. По ID гостевые материалы доступны другим гостям. Разбор возвращается без записи попытки и изменения личного словаря |
| С пустым, неверным или просроченным токеном | Проверка завершается с `401`. Автоматического перехода в гостевой режим нет |

Во время подготовки, опроса статуса, прохождения и отправки результатов используйте один режим. После смены учётной записи ранее полученный ID может стать недоступным. Адрес `shared-materials@lingoway.invalid` зарезервирован для гостевых записей. При чтении сервис проверяет и адрес, и признак отключённого входа. Создание гостевого материала при совпадении адреса с обычной учётной записью вернёт `503`.

| Этап | Адрес в `/api` | Где искать код |
|---|---|---|
| Предпросмотр файла | `POST /materials/extract` | [`text_import.go`](../backend/internal/materials/text_import.go) принимает TXT, MD или DOCX до 2 МиБ. [`docx_text_extractor.go`](../backend/internal/materials/docx_text_extractor.go) разбирает документ в памяти. [`text_validation.go`](../backend/internal/materials/text_validation.go) проверяет UTF-8 и ограничивает итог 20 000 символов |
| Подготовка текста | `POST /materials`, `GET /materials/:material_id` | [`material_handlers.go`](../backend/internal/httpapi/material_handlers.go) принимает `kind=text` и необязательный `module_plan`. [`material_service.go`](../backend/internal/materials/material_service.go) сохраняет источник и работу `prepare_material`. Предпросмотр файла сам по себе этих записей не создаёт |
| Запуск по плану | `GET /modules/:module_id` после успешной подготовки | [`preparation_queue.go`](../backend/internal/materials/preparation_queue.go) создаёт модуль и ставит `generate_module` в очередь. Клиент получает `module_id` из готового материала |
| Отдельное создание модуля | `POST /materials/:material_id/modules`, `GET /modules/:module_id` | [`module_generation_handlers.go`](../backend/internal/httpapi/module_generation_handlers.go) и [`module_generation_service.go`](../backend/internal/materials/module_generation_service.go) проверяют готовность материала, тему, уровень, число и типы заданий, сохраняют дополнительный модуль и работу `generate_module` |
| Опрос очереди | `GET /llm-requests/:request_id` | [`material_http_responses.go`](../backend/internal/httpapi/material_http_responses.go) возвращает статус и безопасное описание ошибки. ID запроса отличается от ID материала и модуля |
| Прохождение | `GET /modules/:module_id/exercises`, `POST /modules/:module_id/results` | [`module_generation_responses.go`](../backend/internal/httpapi/module_generation_responses.go) определяет публичные поля заданий. [`module_results.go`](../backend/internal/materials/module_results.go) сверяет ответы сразу для всего набора, учитывает пропуски и отдаёт разбор |

### Как обработчики продолжают генерацию без браузера

1. В `CreateTextMaterialAndQueuePreparation` сервер проверяет необязательный [план первого урока](CONTRACTS.md#первый-урок-в-фоне) и сохраняет его в параметрах `prepare_material`. После ответа `202` клиент может закрыть страницу. Оба этапа выполняют воркеры Go.
2. При успешной оценке уровня `markMaterialPreparationSucceeded` повторно проверяет тему. Функция `ModulePlan.moduleInput` берёт название из материала. Если план содержит `difficulty="auto"`, она подставляет оценку CEFR текста. Указанный вручную уровень сохраняется без изменения.
3. В той же транзакции `enqueueGeneratedModule` создаёт модуль и работу `generate_module`. В [итог подготовки](DATABASE.md#план-и-запуск-модуля) записываются ID модуля и новой работы. При откате транзакции готовый материал без запланированного модуля не появится.
4. При чтении материала `loadPlannedModuleLink` сверяет эти ID с владельцем и источником. Обработчик возвращает `module_id` для получения модуля и `module_request_id` для диагностики очереди. Клиенту достаточно опрашивать `GET /api/modules/:module_id`. **Второй POST для первого урока не нужен.**

Если план отсутствует, подготовка заканчивается определением CEFR. Для выбора параметров после подготовки или для ещё одного урока по тому же тексту используйте отдельный `POST /api/materials/:material_id/modules`. Этот путь вызывает ту же `enqueueGeneratedModule` с готовым текстом и явным уровнем A1–C2. Запрос к модели для оценки уровня не повторяется.

Каждый создающий POST требует UUID в `Idempotency-Key`. Для повтора после потери связи сохраните ключ и тело, включая порядок типов в плане. Изменение плана при прежнем ключе даёт `409 IDEMPOTENCY_CONFLICT`. Для следующего набора используйте новый ключ и адрес из нового `Location`.

В браузере [GenerationContext.jsx](../frontend/src/features/llm-testing/GenerationContext.jsx) поддерживает [статус рядом с профилем](LLM_MATERIALS.md#фоновая-генерация) после ухода из редактора. [generation.js](../frontend/src/features/llm-testing/generation.js) проверяет сохранённые ID. При восстановлении [lessonFlow.js](../frontend/src/features/llm-testing/lessonFlow.js) выбирает сохранённый модуль, даже если материал указывает на первый набор. Номер фонового запроса из карточки материала подходит только для того же модуля.

### Проверка ответов и сохранение попытки

Для вошедшего ученика [`module_attempts.go`](../backend/internal/materials/module_attempts.go) записывает результаты в `answers` по одной строке на задание, включая пропуски. Общий `response.attempt_key` связывает строки одной попытки. В `POST /api/modules/:module_id/results` ключ `Idempotency-Key` опционален. С тем же ключом и теми же ответами повторная отправка не меняет статистику. Без ключа каждая отправка создаёт новую попытку.

Закрытые ответы получают оценку 0 или 1, открытые — статус `self_review` для сверки с критериями, пропуски — `skipped`. В личный словарь автоматически попадают слова из проверенных заданий на лексику. Запись ответов и обновление словаря выполняются в одной транзакции.

### Очередь и вызов модели

В [`materials/llm_worker.go`](../backend/internal/materials/llm_worker.go) находится общий цикл опроса. [`llm_request_queue.go`](../backend/internal/materials/llm_request_queue.go) выбирает доступную запись с `FOR UPDATE SKIP LOCKED`, записывает токен и срок аренды. Вызов модели выполняется вне этой транзакции. При сохранении проверяется, что аренда ещё действительна. Такой порядок защищает от записи запоздалого результата, если запрос уже перешёл другому обработчику.

| Операция | Вызов модели | Сохранение итога |
|---|---|---|
| `prepare_material` | [`preparation_worker.go`](../backend/internal/materials/preparation_worker.go) вызывает [`DetectCEFRLevel`](../backend/internal/generation/cefr_level_client.go) | [`preparation_queue.go`](../backend/internal/materials/preparation_queue.go) обновляет материал вместе с записью очереди. При наличии плана запускает модуль |
| `generate_module` | [`module_generation_worker.go`](../backend/internal/materials/module_generation_worker.go) вызывает [`GenerateExercises`](../backend/internal/generation/exercise_generation_client.go) | [`module_generation_queue.go`](../backend/internal/materials/module_generation_queue.go) записывает все задания, публикует модуль и завершает запрос в одной транзакции |

Для пошаговой проверки очереди вызывайте экспортированные методы `PreparationWorker.ProcessNextPreparationRequest(ctx)` и `ModuleGenerationWorker.ProcessNextModuleGenerationRequest(ctx)`. Каждый возвращает `(bool, error)`. Значение `true` означает, что обработчик взял работу. Итог смотрите в `llm_requests.status`, поскольку обработчик мог сохранить ошибку провайдера или назначить повтор. При пустой очереди или отсутствии настроенного клиента возвращается `false, nil`. В запущенном приложении те же методы вызывает цикл `RunUntilStopped`.

В пакете [`generation`](../backend/internal/generation/) работа с провайдером отделена от БД. [`chat_completion_client.go`](../backend/internal/generation/chat_completion_client.go) формирует запрос, [`chat_completion_response.go`](../backend/internal/generation/chat_completion_response.go) разбирает ответ и ошибки. [`generated_exercises.go`](../backend/internal/generation/generated_exercises.go) распределяет от 2 до 30 упражнений по выбранным типам и сверяет полученный набор с планом. [`generated_exercise_formats.go`](../backend/internal/generation/generated_exercise_formats.go) проверяет закрытые форматы, [`generated_question.go`](../backend/internal/generation/generated_question.go) — вопросы с цитатой из материала и критериями.

При изменении [инструкций для модели](../backend/internal/generation/prompts/) учитывайте версию, записанную в очереди до обновления приложения. Подробности и примеры запросов собраны в [руководстве по ИИ](LLM_MATERIALS.md).

## Схема и миграции

[`database.Migrate`](../backend/internal/database/migrate.go) использует транзакционную блокировку PostgreSQL `pg_advisory_xact_lock`. При одновременном запуске нескольких экземпляров схему обновляет один из них, остальные ждут. Внутри транзакции порядок такой.

1. `AutoMigrate` создаёт и обновляет [24 таблицы](DATABASE.md#1-карта-24-таблиц) в схеме `public` по перечисленным в функции моделям. Автоматические внешние ключи GORM отключены параметром в [`database.Open`](../backend/internal/database/open.go).
2. Отдельные SQL-выражения разрешают `NULL` в `modules.created_by_user_id` для системных модулей и создают вычисляемую колонку `answers.is_correct`. Значение последней PostgreSQL получает из `score = 1`.
3. [`database/invariants.sql`](../backend/internal/database/invariants.sql) добавляет ограничения, внешние ключи, индексы и триггеры. Файл встраивается в бинарный файл через `go:embed`. Разделитель блоков — `-- migrate:statement`. Внутри функций PL/pgSQL точка с запятой не завершает блок миграции.
4. [`seed.go`](../backend/internal/database/seed.go) заполняет пустой справочник десятью темами. [`seed_placement.go`](../backend/internal/database/seed_placement.go) при пустом банке создаёт по три вопроса на каждый из шести уровней. Правка начального набора в коде сама по себе не перезаписывает непустые таблицы.
5. [`seed_course.go`](../backend/internal/database/seed_course.go) создаёт стартовые уроки только при пустых `course_modules` и `course_exercises`. В новой БД со стандартным набором тем это 12 модулей по три задания на уровнях A1–C2. Сервис ищет темы по `slug`. Если нужной темы нет, он пропускает весь связанный с ней урок. Включать моки для появления уроков не требуется.
6. [`seed_catalog.go`](../backend/internal/database/seed_catalog.go) заполняет каталог, только если одновременно пусты `catalog_materials` и `users`. Карточки подбираются по `slug` из `starterTexts`. Для десяти стандартных тем получится десять текстов. При наличии хотя бы одной учётной записи миграция оставит пустой каталог пустым.

Для [материалов](../backend/internal/models/llm/material.go), [запросов модели](../backend/internal/models/llm/llm_request.go), [модулей](../backend/internal/models/topics/module.go), [упражнений](../backend/internal/models/topics/exercise.go) и [отдельных ответов](../backend/internal/models/llm/answer.go) действуют дополнительные правила. `guard_module_write` запрещает сразу вставить опубликованный модуль. Сначала создают модуль, затем минимум два задания с ключами и пояснениями, затем выставляют `ready`. `guard_exercise_write` защищает опубликованные задания от изменений. `guard_answer_write` проверяет готовность модуля, доступ к нему и неизменность отправленного ответа.

[`models/enums.go`](../backend/internal/models/enums.go) определяет строки для уровней, типов и статусов. [`models/json.go`](../backend/internal/models/json.go) реализует чтение и запись `JSONB` без преобразования данных в строку Base64. При работе с `models.JSON` различайте `nil` для SQL `NULL` и объект `{}`. Структуру конкретного задания проверяет сервис.

**При изменении схемы** обновите модель, список в `Migrate`, ограничения и [`schema.sql`](schema.sql). Если меняется уже существующее именованное ограничение, добавьте явный переход со старой версии. Проверка наличия по имени не заменяет определение. Прогоните миграцию на пустой БД, на тестовой копии предыдущей схемы и повторно без изменения данных. При ошибке `apply database invariant N` ищите N-й блок с учётом разделителя в `invariants.sql`.

## Режим разработки с моками

Обычная проверка приложения проходит с `MOCKS_ENABLED=false`. Для демонстрационных данных используйте отдельную локальную БД. Режим моков сохраняет часть данных в PostgreSQL, а часть — в памяти процесса.

- [`mocks/mocks.go`](../backend/internal/mocks/mocks.go) возвращает исходный роутер при выключенной опции. Пакеты страниц, импортированные через `_` в `cmd/main.go`, при инициализации регистрируют правила. [`mocks/routes.go`](../backend/internal/mocks/routes.go) при включённых моках добавляет маршруты, отсутствующие в реальном API. При совпадении метода и шаблона пути приоритет у настоящего обработчика.
- [`mocks/patch.go`](../backend/internal/mocks/patch.go) и [`common/me.go`](../backend/internal/mocks/common/me.go) позволяют дополнить успешный JSON-ответ `GET /api/me`. При пустом уровне в нём может появиться B2, хотя поле `users.level` всё ещё пустое. Если поведение теста и программы расходится, проверьте `MOCKS_ENABLED`.
- [`fixture_registry.go`](../backend/internal/mocks/fixture_registry.go) собирает зарегистрированные наборы. [`seed_mock_tests.go`](../backend/internal/mocks/seed_mock_tests.go) добавляет служебные данные в реальные таблицы `users`, `materials`, `modules`, `exercises` и `llm_requests`. При конфликте с чужим модулем или заданием транзакция заполнения откатывается. Отключение режима не очищает БД.
- Пара маршрутов [`POST /api/exercises/:exercise_id/answers`](../backend/internal/mocks/lesson/exercises.id.answers.go) и [`GET /api/answers/:answer_id`](../backend/internal/mocks/lesson/answers.id.go) обслуживает демонстрационные задания. [`mock_answers.go`](../backend/internal/mocks/lesson/mock_answers.go) хранит эти ответы в памяти до перезапуска. Для обычного урока нужен путь через `/api/lessons/…`. Подробнее о фикстурах см. в [описании пакета mocks](../backend/internal/mocks/README.md).

## Где менять поведение

| Задача | С чего начать | Что ещё изменить или проверить |
|---|---|---|
| Добавить поле в профиль | Модель в `models/users/profile.go`, начальное значение и преобразования в `profile/service.go` | Добавить поле в запрос и ответ в `profile_handlers.go`, в набор полей `saveProfileRow` и в форму клиента. Проверить чтение до первого сохранения и частичное обновление |
| Добавить тип упражнения | Строковая константа в `models/enums.go`, ограничения таблицы и описание в [шаблонах](exercise-templates.json) | Для курса обновить `formatByType` и `CheckAnswer`. Для генерации обновить план, инструкцию, проверку ответа модели и разбор попытки. В обоих случаях проверить форму клиента, извлечение слов и отображение навыков |
| Изменить условие прохождения модуля | Запросы в `course/program_service.go` | Согласовать подсчёт выполненных заданий в `getProgram`, исключение пройденных модулей в `Generate` и выбор текущего урока в `dashboard.loadContinueLearning` |
| Добавить новый защищённый маршрут | Функция регистрации в `httpapi` и группа `protected` или `admin` в `router.go` | Определить формат входа и ответа, сервис и проверку доступа к записи. Обновить [контракт](CONTRACTS.md) и проверить запросы без входа, с чужим ID и с корректными данными |

## Как проверить изменение

В каталоге [`backend`](../backend/) файл [`go.mod`](../backend/go.mod) задаёт версию Go и зависимости, а [`go.sum`](../backend/go.sum) содержит контрольные суммы. Для локальной проверки из этого каталога выполните команды по очереди.

```sh
go build ./...
go vet ./...
go test -count=1 ./...
```

Для быстрой проверки одной части достаточно указать пакет и имя теста.

| Изменение | Команда из `backend/` | Что ещё проверить вручную |
|---|---|---|
| Расчёт уровня | `go test ./internal/placement -run TestAdaptiveConvergenceAcrossCEFRLevels` | Прервать тест, войти снова, продолжить с того же вопроса и сверить `GET /api/me` с итогом |
| Ответ ученика | `go test ./internal/course -run TestCheckAnswer` | Отправить неверный существующий вариант и несуществующий ID. Сравнить статусы и число попыток |
| Цели и настройки | `go test ./internal/profile ./internal/httpapi -run Settings` | Записать `notifications=false`, изменить недельную цель, убедиться, что уведомления остались выключены |
| Словарь и задание дня | `go test ./internal/progress ./internal/daily` | Запросить задание дважды, проверить совпадение ID. После ответа проверить историю и состояние слова |
| Сводка | `go test ./internal/dashboard ./internal/httpapi` | Сравнить сводку до и после прохождения урока |
| ИИ-упражнения | `go test ./internal/generation ./internal/materials` | Проверить повтор с тем же ключом и доступность заданий только после публикации |

В [`placement_handlers_test.go`](../backend/internal/httpapi/placement_handlers_test.go) показаны два полезных подхода. Тест регистрации маршрутов проверяет существование путей в `NewRouter(nil)`. Тест обработчика подставляет реализацию сервиса с заранее известным ответом и вызывает роутер через `httptest`.

[Тесты стартовых данных](../backend/internal/database/seed_course_test.go) проверяют 60 сочетаний уровней и тем, корректность текстов каталога и все варианты ответа на каждое упражнение стартового курса.

### Тесты с PostgreSQL

Для проверки SQL-запросов, блокировок и внешних ключей задайте в окружении `LINGOWAY_TEST_DATABASE_URL` с адресом отдельной пустой тестовой базы PostgreSQL. Запустите `go test -count=1 -v ./...`. При отсутствии переменной [`testdb.Open(t)`](../backend/internal/testdb/postgres.go) пропускает требующие базы тесты. Рабочий `DATABASE_URL` он не использует.

Внутри теста `tx := testdb.Open(t)` запускает миграции в транзакции. Передавайте `tx` всем проверяемым сервисам. После завершения теста его данные и изменения схемы откатываются. Блокировка миграции удерживается до отката, поэтому тесты разных пакетов могут использовать одну БД. Второй вызов `Open` внутри того же незавершённого теста будет ждать освобождения первой транзакции.

- [`review_queue_integration_test.go`](../backend/internal/progress/review_queue_integration_test.go) проверяет порядок слов при равной сохранности и применение ограничения количества после сортировки.
- [`seed_integration_test.go`](../backend/internal/mocks/seed_integration_test.go) проверяет повторный запуск с фикстурами, сохранность стороннего модуля и откат при конфликте ID задания.
- [`pipeline_integration_test.go`](../backend/internal/materials/pipeline_integration_test.go) проводит материал через очередь с локальным HTTP-сервером вместо внешнего провайдера.
- [`httpapi/learning_integration_test.go`](../backend/internal/httpapi/learning_integration_test.go) проверяет три сценария через `NewRouter`, JWT и PostgreSQL. `TestAdminFlowPostgres` проверяет вход, изменение роли, блокировку, управление темой и карточкой с избранным. `TestLearningFlowPostgres` проверяет обновление старого ограничения статусов ответов, повторяет миграцию и проверяет регистрацию, каталог и избранное, входной тест, сборку программы, первый урок, словарь, прогресс и ответ на пункт дня. `TestPersonalGenerationHTTPPostgres` запускает оба воркера по одному шагу. Локальный HTTP-сервер имитирует ответы модели. Тест проверяет границы доступа для гостя и другого пользователя, отсутствие ключей в выдаче заданий, повторную отправку результатов и запрет засчитывать личную тренировку как входной тест.

Оба HTTP-сценария можно запустить из `backend` командой `go test -count=1 -v ./internal/httpapi -run 'Test(LearningFlow|PersonalGenerationHTTP)Postgres$'`. Проверьте, что напротив обоих тестов указано `PASS`. При отсутствии тестовой БД Go выведет `SKIP`.

### Диагностика по симптомам

| Симптом | Что проверить первым |
|---|---|
| Сервер не открыл порт | Посмотрите сообщение при запуске. `load configuration` указывает на значения окружения, `connect to PostgreSQL` на соединение, `migrate database` на схему или начальные данные |
| Каталог виден, но в программе нет уроков | Проверьте `users.level`, `generated_at`, выбранные темы и состав `course_modules`. Тексты из `catalog_materials` автоматически в программу не включаются |
| Урок есть, но запрос по его ID даёт `404` | Сверьте пользователя, путь `/lessons` или `/modules` и наличие записи в `user_program_modules`. После пересборки старый урок мог выйти из программы |
| Генерация вернула `503` | Проверьте сообщение запуска о фоновых обработчиках, наличие ключей и передачу сервисов через `RouterOptions`. В тестах `NewRouter(db)` без опций оставляет сервисы материалов пустыми |
| Материал уже `ready`, а упражнений нет | Проверьте, был ли в первом POST `module_plan`. С ним читайте модуль по `module_id`, а при отдельном запуске — по адресу из ответа на создание модуля. [SQL для проверки связи](DATABASE.md#план-и-запуск-модуля) показывает оба этапа |
| Принятый запрос долго не завершается | Прочитайте `GET /api/llm-requests/:request_id`, затем проверьте в БД `status`, `available_at`, `attempt_count`, `lease_expires_at` и `error_code`. Не выводите ключи провайдера и исходные тексты в логи |
| Модификация SQL или инструкции не видна | Проверьте, что бинарный файл или образ бэкенда пересобран после изменения встроенных файлов, и выясните, какая версия инструкции записана в очереди |
