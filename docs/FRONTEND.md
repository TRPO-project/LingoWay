# Как устроен интерфейс LingoWay

Начните с [таблицы маршрутов](#карта-экранов), если знаете адрес страницы. Для ошибки в задании сначала определите, где его открыли. Курсовой урок и урок по собственному тексту используют разные API и сохраняют ответы в разные моменты.

- В **программе** адрес выглядит как `/lessons/12`. [Страница урока](../frontend/src/pages/Lesson.jsx) отправляет ответ на каждый вопрос отдельно.
- После **генерации** адрес всегда `/lesson`. [Компонент урока по тексту](../frontend/src/features/llm-testing/Lesson.jsx) собирает ответы и отправляет их вместе при завершении.
- Во **входном тесте** и **задании дня** форму показывает общий [TestPlayer](../frontend/src/features/test-player/TestPlayer.jsx). Обработчик отправки передаёт конкретная страница.

См. также [запуск проекта](../README.md), [серверные обработчики](BACKEND.md), [HTTP-контракты](CONTRACTS.md) и [генерацию упражнений на сервере](LLM_MATERIALS.md).

## Запуск и проверка

[package.json](../frontend/package.json) задаёт версии React, React Router, Vite и jsdom. Для установки зависимостей используйте Node.js 22.x начиная с 22.13 или Node.js 24 и новее. Точные версии пакетов зафиксированы в [package-lock.json](../frontend/package-lock.json).

Для отдельного запуска откройте PowerShell в корне проекта и выполните команды ниже.

```powershell
Set-Location frontend
npm.cmd ci
npm.cmd test
npm.cmd run build
npm.cmd run dev
```

Для тестов и сборки сервер не нужен. Для ручной проверки откройте [локальное приложение](http://127.0.0.1:5173) и запустите сервер по [инструкции](../README.md). В других оболочках используйте `npm` вместо `npm.cmd`.

- [vite.config.js](../frontend/vite.config.js) задаёт для разработки и предварительного просмотра порт 5173. Если он занят, Vite завершит запуск с ошибкой. Для просмотра собранной папки `dist` остановите dev-сервер и выполните `npm.cmd run preview`.
- Браузер обращается к относительным путям `/api/...`. Локальный Vite проксирует запросы на `http://127.0.0.1:8080`. Если порт Go изменён, задайте, например, `$env:API_PROXY_TARGET = 'http://127.0.0.1:8081'` перед запуском Vite.
- [Dockerfile](../frontend/Dockerfile) содержит стадии `development`, `build` и `production`. В корне `docker compose up --build` подключает [override](../docker-compose.override.yml) с Vite, каталогом исходников и опросом файлов через `CHOKIDAR_USEPOLLING`. Команда `docker compose -f docker-compose.yml up --build` использует [основную конфигурацию](../docker-compose.yml) с nginx. [Шаблон nginx](../frontend/nginx.conf.template) отправляет `/api/` на Go, ограничивает тело запроса 4 МиБ и возвращает `index.html` при прямом открытии маршрутов приложения.
- Ключи модели и секрет подписи JWT нужны только Go. Не передавайте их через параметры сборки или переменные `VITE_*`.

## Точка входа и сессия

1. [index.html](../frontend/index.html) содержит контейнер `#root`. [main.jsx](../frontend/src/main.jsx) подключает глобальные стили и монтирует `BrowserRouter → AuthProvider → App`.
2. [App.jsx](../frontend/src/App.jsx) сопоставляет URL с компонентами. Вложенные маршруты рендерятся на месте `Outlet` после проверки доступа. Неизвестный адрес возвращает на `/`.
3. [AuthContext.jsx](../frontend/src/auth/AuthContext.jsx) читает из `localStorage` запись `lingoway.auth` с токеном и пользователем. После входа и при загрузке приложения с токеном проверяет профиль через `GET /api/me`. Методы `signIn`, `updateUser` и `signOut` обновляют состояние и хранилище. При недоступном хранилище сессия работает в памяти.
4. [RequireAuth.jsx](../frontend/src/auth/RequireAuth.jsx) перенаправляет гостя на `/auth` и сохраняет исходный путь с параметрами в `location.state.from`. После входа или регистрации пользователь возвращается туда или на главную. Кнопка «Начать обучение» на лендинге передаёт гостю `from: '/program'`, поэтому после регистрации сразу запускается проверка уровня. Сервер самостоятельно проверяет токен, блокировку и права.
5. [RequirePlacement.jsx](../frontend/src/auth/RequirePlacement.jsx) читает `GET /api/placement-test/status` перед открытием блока обучения. Пока тест не завершён, пользователь переходит на `/placement-test`. Если запрос завершился с ошибкой сети, появляется кнопка повтора.
6. [SiteHeader.jsx](../frontend/src/components/SiteHeader.jsx) показывает ссылки, фактический уровень после теста, аватар и доступный администраторам раздел «Управление». [Workspace.jsx](../frontend/src/components/Workspace.jsx) объединяет шапку и рабочую область генерации, каталога, управления и прогресса.

## Карта экранов

В столбце запросов опущен общий префикс `/api`. Обозначение `:id` означает подстановку числового идентификатора. Названия файлов ниже даны относительно [frontend/src](../frontend/src/).

| Адрес | Страница | Доступ и источник данных |
|---|---|---|
| `/` | [Home](../frontend/src/pages/Home.jsx), [Landing](../frontend/src/pages/Landing.jsx) | Гость видит лендинг с примером учебного пути. После входа `Home` выбирает лендинг либо дашборд по ответу `GET /placement-test/status`. |
| `/auth`, переход с `/login` | [Auth](../frontend/src/pages/Auth.jsx) | [auth/authApi.js](../frontend/src/auth/authApi.js) вызывает `POST /auth/register` или `POST /auth/login`, проверяет наличие `token` и `user`. |
| `/llm-testing`, `/generate` | [LlmTesting](../frontend/src/pages/LlmTesting.jsx) | Генерация доступна всем. При входе запросы содержат JWT и редактор получает темы через `GET /topics`. |
| `/lesson` | [LlmTesting](../frontend/src/pages/LlmTesting.jsx) | Нужен модуль текущего сеанса редактора. Без него откроется `/generate`. [Порядок запросов](#генерация-по-материалу). |
| `/placement-test` | [PlacementTest](../frontend/src/pages/PlacementTest.jsx) | Вход. [placementApi.js](../frontend/src/api/placementApi.js) читает статус и вызывает `POST /placement-test/start`, затем `POST /placement-test/answer`. |
| `/topics` | [TopicsGoals](../frontend/src/pages/TopicsGoals.jsx) | Вход. [preferencesApi.js](../frontend/src/api/preferencesApi.js) читает и сохраняет цели и недельную нагрузку через `GET` и `PATCH /me/preferences`. Затем `POST /me/program` создаёт план. |
| `/dashboard` | [Dashboard](../frontend/src/pages/Dashboard.jsx) | Вход и тест. [dashboardApi.js](../frontend/src/api/dashboardApi.js) запрашивает `GET /me/dashboard`. Сводные показатели и ссылки заданий приходят с сервера. |
| `/program` | [Program](../frontend/src/pages/Program.jsx) | Вход и тест. [programApi.js](../frontend/src/api/programApi.js) читает программу через `GET /me/program`, пересоздаёт через `POST /me/program`. |
| `/practice` | [Practice](../frontend/src/pages/Practice.jsx) | Вход и тест. [lessonsApi.js](../frontend/src/api/lessonsApi.js) получает до 100 уроков программы через `GET /lessons?limit=100`. |
| `/lessons/:lessonId` | [Lesson](../frontend/src/pages/Lesson.jsx) | Вход и тест. `GET /lessons/:id` возвращает карточку. [testingApi.js](../frontend/src/api/testingApi.js) запрашивает страницы заданий и отправляет отдельные ответы. |
| `/daily-task` | [DailyTask](../frontend/src/pages/DailyTask.jsx) | Вход и тест. [dailyTaskApi.js](../frontend/src/api/dailyTaskApi.js) получает `GET /me/daily-task` и отправляет `POST /me/daily-task/items/:id/answer`. |
| `/materials`, `/catalog`, `/catalog/:id` | [CatalogPage](../frontend/src/pages/Catalog.jsx) | Вход. `GET /topics`, `GET /me/topics`, список `GET /catalog/materials` и карточка `GET /catalog/materials/:id`. |
| `/profile` | [Profile](../frontend/src/pages/Profile.jsx) | Вход. [profileApi.js](../frontend/src/api/profileApi.js) получает `GET /me/profile`. Здесь же выбор тем каталога, переход к целям, настройки и выход. |
| `/settings` | [Settings](../frontend/src/pages/Settings.jsx) | Вход. [settingsApi.js](../frontend/src/api/settingsApi.js) читает и меняет `/me/settings`. [options.js](../frontend/src/features/profile-settings/options.js) задаёт варианты дневной цели, сложности и английского. |
| `/progress` | [Progress](../frontend/src/pages/Progress.jsx) | Вход. `GET /me/progress`, `GET` и `POST /me/dictionary/words`. После добавления слова страница возвращается к началу списка и обновляет показатели. |
| `/admin` | [AdminPage](../frontend/src/pages/Catalog.jsx) | Вход и роль `admin`. После `GET /admin/dashboard` открывается [управление](../frontend/src/features/catalog/Admin.jsx) материалами, темами и пользователями. |

## Генерация по материалу

Основная функция `generate` находится в [pages/LlmTesting.jsx](../frontend/src/pages/LlmTesting.jsx). Вызываемые компоненты и клиент API лежат в [features/llm-testing](../frontend/src/features/llm-testing/).

| Шаг | Исполнитель | Что происходит |
|---|---|---|
| Ввод | [MaterialEditor.jsx](../frontend/src/features/llm-testing/MaterialEditor.jsx) | Текст вводят вручную, берут из каталога или извлекают из TXT, MD, DOCX до 2 МиБ. Файл отправляется как `multipart/form-data` в `POST /api/materials/extract`. Извлечённый текст можно поправить до создания материала. |
| Настройки | [ExerciseSettings.jsx](../frontend/src/features/llm-testing/ExerciseSettings.jsx), [exerciseTypes.js](../frontend/src/features/llm-testing/exerciseTypes.js) | Группы и отдельные типы, уровень CEFR, тема и количество. Лимит текста составляет 20 000 символов. Заданий от 2 до 30, минимум по одному на выбранный тип. |
| Подготовка | [api.js](../frontend/src/features/llm-testing/api.js), `createMaterial` | `POST /api/materials` возвращает `202` и адрес в `Location`. Клиент читает его до статуса `ready` либо `failed`. При автоматическом уровне используется `level` подготовленного материала. |
| Генерация | `createModule` | `POST /api/materials/:id/modules` создаёт отдельную задачу. По второму `Location` клиент ждёт готовности модуля. В «Статусе фоновых задач» кнопка запрашивает `GET /api/llm-requests/:id` для выбранного шага. |
| Показ | `getExercises` | `GET /api/modules/:id/exercises` запрашивает по 20 заданий. Смещение растёт на число полученных элементов. После проверки общего количества открывается `/lesson`. |
| Завершение | [Lesson.jsx](../frontend/src/features/llm-testing/Lesson.jsx), [results.js](../frontend/src/features/llm-testing/results.js) | `collectAnswers` привязывает ответы к ID упражнений. `POST /api/modules/:id/results` возвращает массив `items`. `buildReview` сверяет его с исходным порядком заданий, подставляет подписи по ID и показывает ключи и объяснения. |

**Кому принадлежат данные.** При наличии токена клиент посылает `Authorization: Bearer …` на всех шагах, включая загрузку файла и чтение статуса. Для авторизованного пользователя сервер сохраняет попытку и пополняет словарь по проверенным заданиям с лексикой. Гостевые материалы имеют общего технического владельца и доступны другим гостям по ID. Гостевой разбор не попадает в личную историю. Выбирайте режим до загрузки текста.

**Как работают повторы.** `sourceRequest` и `moduleRequest` держат параметры, UUID, полученный адрес и готовый результат каждого шага. При обрыве связи или тайм-ауте создания клиент один раз повторяет POST с тем же `Idempotency-Key`. Получив адрес, он продолжает чтение по нему. Изменение типов или количества создаёт новый запрос модуля и позволяет повторно использовать подготовленный материал. При проверке ответов `LessonAttempt` хранит отдельный UUID. Повтор с неизменившимися ответами сохраняет этот UUID.

**Что хранит вкладка.** Пока ученик переключается между редактором и сгенерированным уроком, форма и ответы остаются в памяти React. Переход на другую страницу, перезагрузка, смена аккаунта или новый модуль сбрасывают текущую попытку в интерфейсе. Восстановление ранее сохранённой попытки из базы отдельным экраном не реализовано.

**Как показать результат.** Закрытые форматы `single_choice`, `matching` и `word_order` получают от сервера `correct` или `incorrect`. Пустой ответ даёт `skipped`. Открытый `free_text` получает `self_review` с критериями и, если есть, примером ответа. Он не входит в число оцениваемых заданий.

## Обучение и ежедневная практика

[api/client.js](../frontend/src/api/client.js) принимает полный путь с префиксом `/api`, передаёт JWT и JSON, возвращает `{ status, payload }` либо выбрасывает `ApiError`. Отдельные клиенты проверяют обязательные поля ответа. У авторизации и предпочтений есть собственные функции обработки ошибок. Контракт ответа зависит от сценария.

- **Входной тест.** [PlacementTest](../frontend/src/pages/PlacementTest.jsx) получает один вопрос. После ответа сервер возвращает следующий шаг или итог. На новом шаге меняется `key` компонента, поэтому прошлый выбор не переносится. Итог обновляет уровень в сессии, кнопка «Продолжить» открывает `/topics`. После сохранения целей и создания программы открывается `/program`.
- **Программа.** [Program](../frontend/src/pages/Program.jsx) строит список из `units`, ссылка на урок использует `lesson_id`. Последующие уроки со статусом `locked` помечены «Далее». Открыть можно любой урок программы. [Lesson](../frontend/src/pages/Lesson.jsx) показывает вводный раздел при наличии теории или словаря, иначе сразу начинает практику. `POST /api/lessons/:lesson_id/exercises/:exercise_id/answers` принимает `{ response }`. После ответа со статусом `checked` видны результат и пояснение. Сервер сохраняет попытку и обновляет словарь для заданий с целевой лексикой. Итоговый экран считает долю правильных ответов этой попытки. В прогресс программы входят все задания, на которые уже отвечали.
- **Задание дня.** [DailyTask](../frontend/src/pages/DailyTask.jsx) оставляет в очереди пункты без `answered`. После каждого ответа обновляет счётчики из `daily_task`. Если сервер вернул `409 ITEM_ALREADY_ANSWERED`, страница заново загружает задание и пропускает уже отвеченные пункты. Для карточки `word_recall` кнопки «Помню» и «Не помню» передают логическое поле `remembered`. Значение `false` тоже завершает вопрос.

В каталоге [features/test-player](../frontend/src/features/test-player/) файл [ExerciseForm.jsx](../frontend/src/features/test-player/ExerciseForm.jsx) рисует элементы ввода по `content.format`. [TestPlayer.jsx](../frontend/src/features/test-player/TestPlayer.jsx) хранит ответы и результаты по позициям, блокирует повторную отправку во время проверки и вызывает переданные страницей `onSubmit` и `onFinish`. Входной тест сам переключает вопросы и скрывает подсказку через `revealFeedback={false}`. [exerciseTypes.js](../frontend/src/features/test-player/exerciseTypes.js) отвечает за подписи типов.

## Каталог, профиль и управление

- [features/catalog/account.js](../frontend/src/features/catalog/account.js) связывает `useSession` с общим `AuthContext`. Запрос `session.request('/me/topics')` проходит через `accountRequest` из [клиента материалов](../frontend/src/features/llm-testing/api.js), который сам подставляет `/api`. В этом интерфейсе передавайте путь без префикса.
- `useResource(load, key)` читает данные при смене ключа, функции загрузки или версии `reload`. Ключ `null` приостанавливает загрузку. Возвращайте стабильную функцию через `useCallback`, чтобы не запускать запрос на каждом рендере. При уходе со страницы `AbortController` отменяет ненужное чтение. `useAction` защищает формы от повторной отправки и возвращает состояние ошибки.
- [Account.jsx](../frontend/src/features/catalog/Account.jsx) содержит `Resource`, `ErrorMessage`, `Pagination` и `ProfileTopics`. В профиле ученик выбирает темы и меняет их порядок. `PUT /api/me/topics` отправляет полный список `topic_ids`. Максимум тем задаёт ответ `max_topics`. Темы влияют на каталог и подбор модулей при создании плана. Чтобы применить изменения к программе, сохраните темы, перейдите по ссылке к целям на `/topics` и нажмите «Создать план». Учебные цели и недельное время хранятся отдельно в `/api/me/preferences`.
- [Catalog.jsx](../frontend/src/features/catalog/Catalog.jsx) применяет выбранные темы как начальный фильтр и показывает страницы по 20 карточек. Избранное меняется через `PUT` или `DELETE /api/catalog/materials/:id/favorite`. Для текстового материала до 20 000 символов кнопка передаёт в редактор карточку через `location.state.source`. После заполнения формы редактор убирает её из истории. Для ссылки доступен переход к внешнему источнику.
- [Admin.jsx](../frontend/src/features/catalog/Admin.jsx) работает с `/api/admin/catalog/materials`, `/api/admin/topics` и `/api/admin/users`. Материал заменяется целиком через `PUT`, имя темы и права пользователя меняются через `PATCH`. Для удаления темы или материала нужна вторая кнопка подтверждения. Редактирование собственной роли и блокировки отключено.

## Где вносить изменения

| Задача | Какие файлы проверить |
|---|---|
| Добавить страницу | Создайте компонент в [pages](../frontend/src/pages/), зарегистрируйте его в [App.jsx](../frontend/src/App.jsx) на нужном уровне доступа. Для ссылки в меню измените [SiteHeader.jsx](../frontend/src/components/SiteHeader.jsx). |
| Изменить общие стили | [styles.css](../frontend/src/styles.css) задаёт базовые правила документа. [ui.css](../frontend/src/ui.css) задаёт переменные, шапку, контейнеры и кнопки. Стили экранов лежат рядом с компонентами в `pages/*.css`. |
| Изменить стили упражнений | Для курса, входного теста и задания дня используйте [TestPlayer.css](../frontend/src/features/test-player/TestPlayer.css). Для редактора и урока по тексту — [llm-testing.css](../frontend/src/features/llm-testing/llm-testing.css) и [lesson-review.css](../frontend/src/features/llm-testing/lesson-review.css). [portal.css](../frontend/src/features/catalog/portal.css) задаёт фильтры, карточки и формы. |
| Добавить тип упражнения | Проверьте [примеры](exercise-examples.json), [шаблоны](exercise-templates.json) и серверную валидацию. Если формат уже существует, дополните соответствующий `exerciseTypes.js`. Новый формат требует также формы, проверки заполненности, сериализации и разбора ответа. Проверьте оба компонента урока, если формат доступен в обоих сценариях. |
| Изменить запрос | Найдите страницу в таблице, перейдите к клиенту и сопоставьте тело и код ответа с [контрактами](CONTRACTS.md) и [обработчиком Go](../backend/internal/httpapi/). Обновите тесты вместе с контрактом. |

## Отладка и ограничения

| Симптом | Что проверить |
|---|---|
| В браузере не открывается глубокая ссылка | Для dev-сервера проверьте порт 5173. Для nginx проверьте `try_files` в шаблоне. Если открывается `/generate` вместо `/lesson`, текущего модуля нет в памяти страницы. |
| Запросы к API не доходят | Откройте `/api/health` на том же адресе, что и страницу. Ответ `{"status":"ok"}` проверяет HTTP. Затем проверьте `API_PROXY_TARGET` и журнал сервера. |
| Снова открывается вход или тест | В Network проверьте статус `/api/me` и `/api/placement-test/status`, наличие заголовка авторизации, коды `401`, `ACCOUNT_BLOCKED` и `PLACEMENT_REQUIRED`. Не публикуйте токен или необработанные заголовки. |
| Генерация не завершается | В Network посмотрите первый POST с ошибкой, `Location` и состояние соответствующей задачи. У одного HTTP-запроса лимит 15 секунд, у ожидания каждого ресурса — 5 минут с интервалом 2 секунды. «Остановить ожидание» прерывает опрос в браузере. Сервер продолжает обработку. |
| Уровень определён, но модуль не создан | Проверьте существование выбранной темы, количество и типы упражнений, статус второго POST и настройку модели на сервере. Индикатор API проверяет только `/api/health`. |
| В программе нет уроков | Проверьте завершение теста, `generated_at` и `units` в `GET /api/me/program`. Без `generated_at` программу ещё не создавали. Если дата есть, проверьте наличие непройденных модулей курса по уровню и темам из профиля. При смене тем создайте план заново. Генерация по собственному тексту открывается отдельно. |

Компонент [NotImplemented](../frontend/src/components/NotImplemented.jsx) используется для восстановления пароля, смены пароля, подключения внешних аккаунтов и удаления учётной записи. Эти действия пока не отправляют запросов. [StubPage](../frontend/src/pages/StubPage.jsx) остаётся вспомогательным компонентом без зарегистрированного маршрута. Страница прогресса показывает сводку и позволяет пополнять словарь. Редактирование и удаление слов, история заданий дня, управление курсовыми модулями и упражнениями доступны через серверный API без отдельных экранов интерфейса.

### Автотесты

- [app.test.js](../frontend/test/app.test.js) монтирует React и BrowserRouter в jsdom, подменяет `fetch` и воспроизводит переходы пользователя. Здесь проверяются маршруты, права, формы, передача JWT и повтор проверки после сетевой ошибки.
- [generation.test.js](../frontend/test/generation.test.js) проверяет HTTP-клиент, повторы с UUID, отмену ожидания, обработку ошибки модели, загрузку страниц и разбор четырёх форматов ответов.

Тесты запускаются командой `npm.cmd test` из `frontend`. Для проверки реальной связи с Go, PostgreSQL и моделью пройдите [сценарий генерации](LLM_MATERIALS.md) на запущенном приложении. Визуальную проверку на узком экране выполняйте в браузере, поскольку jsdom не рассчитывает раскладку CSS.
