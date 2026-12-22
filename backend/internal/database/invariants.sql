-- Дополнительные гарантии PostgreSQL для моделей GORM.
-- Источник структуры и имён: docs/schema.sql (общая схема v0.2).
-- Файл выполняется после AutoMigrate внутри транзакции миграции.
-- Сначала создаются составные UNIQUE, затем CHECK и FK, затем индексы и триггеры.
-- Сохраняем точные имена bootstrap: повторный запуск не дублирует его ограничения.
-- При изменении схемы синхронизируйте docs/schema.sql, модели и этот файл.
-- Изменение установленного ограничения требует явной миграции, как у answers_status_check.
-- PK, NOT NULL и уникальность topics.slug обслуживает GORM; вычисляемый
-- answers.is_correct создаёт Go-миграция. Здесь нет внешних BEGIN/COMMIT.
-- SQL использует возможности PostgreSQL 16; PG18 NOT NULL constraints не экспортируются.

-- Ordinal preserves UNIQUE -> CHECK -> FK dependency order.
-- Keep definitions as data so all 76 constraints share one idempotent installer.
DO $$
DECLARE
    constraint_record record;
BEGIN
    -- Старый CHECK разрешал только pending/checked/failed. Обновляем его
    -- один раз, в той же транзакции, что и установка новых ограничений.
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conrelid = 'public.answers'::regclass
                 AND conname = 'answers_status_check'
                 AND pg_get_constraintdef(oid) NOT LIKE '%self_review%') THEN
        ALTER TABLE public.answers DROP CONSTRAINT answers_status_check;
    END IF;
    FOR constraint_record IN
        SELECT * FROM (VALUES
        (1, 'answers', 'answers_id_user_id_key',
            $ddl$UNIQUE (id, user_id)$ddl$),
        (2, 'answers', 'answers_user_id_request_key_key',
            $ddl$UNIQUE (user_id, request_key)$ddl$),
        (3, 'exercises', 'exercises_module_id_position_key',
            $ddl$UNIQUE (module_id, "position")$ddl$),
        (4, 'llm_requests', 'llm_requests_owner_user_id_operation_request_key_key',
            $ddl$UNIQUE (owner_user_id, operation, request_key)$ddl$),
        (5, 'materials', 'materials_id_owner_user_id_key',
            $ddl$UNIQUE (id, owner_user_id)$ddl$),
        (6, 'materials', 'materials_owner_user_id_request_key_key',
            $ddl$UNIQUE (owner_user_id, request_key)$ddl$),
        (7, 'modules', 'modules_id_created_by_user_id_key',
            $ddl$UNIQUE (id, created_by_user_id)$ddl$),
        (8, 'answers', 'answers_check',
            $ddl$CHECK (status = 'checked'::text AND score IS NOT NULL AND feedback IS NOT NULL AND checked_at IS NOT NULL OR status <> 'checked'::text AND score IS NULL AND feedback IS NULL AND checked_at IS NULL)$ddl$),
        (9, 'answers', 'answers_check1',
            $ddl$CHECK ((status = 'failed'::text) = (error_code IS NOT NULL))$ddl$),
        (10, 'answers', 'answers_response_check',
            $ddl$CHECK (jsonb_typeof(response) = 'object'::text)$ddl$),
        (11, 'answers', 'answers_score_check',
            $ddl$CHECK (score >= 0::numeric AND score <= 1::numeric)$ddl$),
        (12, 'answers', 'answers_status_check',
            $ddl$CHECK (status = ANY (ARRAY['pending'::text, 'checked'::text, 'failed'::text, 'self_review'::text, 'skipped'::text]))$ddl$),
        (13, 'exercises', 'exercises_answer_key_check',
            $ddl$CHECK (jsonb_typeof(answer_key) = 'object'::text)$ddl$),
        (14, 'exercises', 'exercises_content_check',
            $ddl$CHECK (jsonb_typeof(content) = 'object'::text)$ddl$),
        (15, 'exercises', 'exercises_instruction_check',
            $ddl$CHECK (length(btrim(instruction)) > 0)$ddl$),
        (16, 'exercises', 'exercises_position_check',
            $ddl$CHECK ("position" > 0)$ddl$),
        (17, 'exercises', 'exercises_question_text_check',
            $ddl$CHECK (length(btrim(question_text)) > 0)$ddl$),
        (18, 'exercises', 'exercises_type_check',
            $ddl$CHECK (type = ANY (ARRAY['vocabulary_gap'::text, 'vocabulary_matching_translation'::text, 'vocabulary_matching_definition'::text, 'vocabulary_context_choice'::text, 'grammar_brackets'::text, 'grammar_tense'::text, 'grammar_word_order'::text, 'comprehension_question'::text, 'reasoning_question'::text]))$ddl$),
        (19, 'llm_requests', 'llm_requests_attempt_count_check',
            $ddl$CHECK (attempt_count >= 0)$ddl$),
        (20, 'llm_requests', 'llm_requests_check',
            $ddl$CHECK (operation = 'prepare_material'::text AND material_id IS NOT NULL AND module_id IS NULL AND answer_id IS NULL OR operation = 'generate_module'::text AND material_id IS NULL AND module_id IS NOT NULL AND answer_id IS NULL OR operation = 'check_answer'::text AND material_id IS NULL AND module_id IS NULL AND answer_id IS NOT NULL)$ddl$),
        (21, 'llm_requests', 'llm_requests_check1',
            $ddl$CHECK (status = 'running'::text AND lease_token IS NOT NULL AND lease_expires_at IS NOT NULL AND attempt_count > 0 OR status <> 'running'::text AND lease_token IS NULL AND lease_expires_at IS NULL)$ddl$),
        (22, 'llm_requests', 'llm_requests_check2',
            $ddl$CHECK ((status = ANY (ARRAY['succeeded'::text, 'failed'::text])) = (finished_at IS NOT NULL))$ddl$),
        (23, 'llm_requests', 'llm_requests_check3',
            $ddl$CHECK ((status = 'failed'::text) = (error_code IS NOT NULL))$ddl$),
        (24, 'llm_requests', 'llm_requests_check4',
            $ddl$CHECK (status <> 'succeeded'::text OR result IS NOT NULL)$ddl$),
        (25, 'llm_requests', 'llm_requests_operation_check',
            $ddl$CHECK (operation = ANY (ARRAY['prepare_material'::text, 'generate_module'::text, 'check_answer'::text]))$ddl$),
        (26, 'llm_requests', 'llm_requests_parameters_check',
            $ddl$CHECK (jsonb_typeof(parameters) = 'object'::text)$ddl$),
        (27, 'llm_requests', 'llm_requests_prompt_version_check',
            $ddl$CHECK (length(btrim(prompt_version)) > 0)$ddl$),
        (28, 'llm_requests', 'llm_requests_result_check',
            $ddl$CHECK (jsonb_typeof(result) = 'object'::text)$ddl$),
        (29, 'llm_requests', 'llm_requests_status_check',
            $ddl$CHECK (status = ANY (ARRAY['queued'::text, 'running'::text, 'succeeded'::text, 'failed'::text]))$ddl$),
        (30, 'materials', 'materials_check',
            $ddl$CHECK (kind = 'text'::text AND source_text IS NOT NULL AND length(btrim(source_text)) > 0 AND source_url IS NULL AND object_key IS NULL OR kind = 'url'::text AND source_url IS NOT NULL AND length(btrim(source_url)) > 0 AND source_text IS NULL AND object_key IS NULL OR (kind = ANY (ARRAY['file'::text, 'audio'::text])) AND object_key IS NOT NULL AND length(btrim(object_key)) > 0 AND source_text IS NULL AND source_url IS NULL AND content_type IS NOT NULL AND size_bytes IS NOT NULL AND content_sha256 IS NOT NULL)$ddl$),
        (31, 'materials', 'materials_check1',
            $ddl$CHECK (status <> 'ready'::text OR extracted_text IS NOT NULL AND length(btrim(extracted_text)) >= 1 AND length(btrim(extracted_text)) <= 200000 AND level IS NOT NULL)$ddl$),
        (32, 'materials', 'materials_check2',
            $ddl$CHECK ((status = 'failed'::text) = (error_code IS NOT NULL))$ddl$),
        (33, 'materials', 'materials_content_sha256_check',
            $ddl$CHECK (content_sha256 ~ '^[0-9a-f]{64}$'::text)$ddl$),
        (34, 'materials', 'materials_kind_check',
            $ddl$CHECK (kind = ANY (ARRAY['text'::text, 'file'::text, 'url'::text, 'audio'::text]))$ddl$),
        (35, 'materials', 'materials_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (36, 'materials', 'materials_size_bytes_check',
            $ddl$CHECK (size_bytes > 0)$ddl$),
        (37, 'materials', 'materials_status_check',
            $ddl$CHECK (status = ANY (ARRAY['pending'::text, 'ready'::text, 'failed'::text]))$ddl$),
        (38, 'materials', 'materials_title_check',
            $ddl$CHECK (length(btrim(title)) >= 1 AND length(btrim(title)) <= 200)$ddl$),
        (39, 'modules', 'modules_check',
            $ddl$CHECK ((status = 'ready'::text) = (published_at IS NOT NULL))$ddl$),
        (40, 'modules', 'modules_difficulty_check',
            $ddl$CHECK (difficulty = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (41, 'modules', 'modules_material_owner_check',
            $ddl$CHECK (material_id IS NULL OR created_by_user_id IS NOT NULL)$ddl$),
        (42, 'modules', 'modules_material_visibility_check',
            $ddl$CHECK (material_id IS NULL OR visibility = 'private'::text)$ddl$),
        (43, 'modules', 'modules_private_creator_check',
            $ddl$CHECK (visibility <> 'private'::text OR created_by_user_id IS NOT NULL)$ddl$),
        (44, 'modules', 'modules_status_check',
            $ddl$CHECK (status = ANY (ARRAY['draft'::text, 'generating'::text, 'ready'::text, 'failed'::text]))$ddl$),
        (45, 'modules', 'modules_title_check',
            $ddl$CHECK (length(btrim(title)) >= 1 AND length(btrim(title)) <= 200)$ddl$),
        (46, 'modules', 'modules_visibility_check',
            $ddl$CHECK (visibility = ANY (ARRAY['private'::text, 'public'::text]))$ddl$),
        (47, 'topics', 'topics_name_check',
            $ddl$CHECK (length(btrim(name)) >= 1 AND length(btrim(name)) <= 100)$ddl$),
        (48, 'topics', 'topics_slug_check',
            $ddl$CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'::text)$ddl$),
        (49, 'users', 'users_email_check',
            $ddl$CHECK (length(btrim(email)) >= 3 AND length(btrim(email)) <= 320)$ddl$),
        (50, 'users', 'users_name_check',
            $ddl$CHECK (length(btrim(name)) >= 1 AND length(btrim(name)) <= 100)$ddl$),
        (51, 'users', 'users_password_hash_check',
            $ddl$CHECK (length(btrim(password_hash)) > 0)$ddl$),
        (52, 'users', 'users_role_check',
            $ddl$CHECK (role = ANY (ARRAY['student'::text, 'teacher'::text, 'admin'::text]))$ddl$),
        (53, 'answers', 'answers_exercise_id_fkey',
            $ddl$FOREIGN KEY (exercise_id) REFERENCES public.exercises(id) ON DELETE CASCADE$ddl$),
        (54, 'answers', 'answers_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id)$ddl$),
        (55, 'exercises', 'exercises_module_id_fkey',
            $ddl$FOREIGN KEY (module_id) REFERENCES public.modules(id) ON DELETE CASCADE$ddl$),
        (56, 'llm_requests', 'llm_requests_answer_id_owner_user_id_fkey',
            $ddl$FOREIGN KEY (answer_id, owner_user_id) REFERENCES public.answers(id, user_id) ON DELETE CASCADE$ddl$),
        (57, 'llm_requests', 'llm_requests_material_id_owner_user_id_fkey',
            $ddl$FOREIGN KEY (material_id, owner_user_id) REFERENCES public.materials(id, owner_user_id) ON DELETE CASCADE$ddl$),
        (58, 'llm_requests', 'llm_requests_module_id_owner_user_id_fkey',
            $ddl$FOREIGN KEY (module_id, owner_user_id) REFERENCES public.modules(id, created_by_user_id) ON DELETE CASCADE$ddl$),
        (59, 'llm_requests', 'llm_requests_owner_user_id_fkey',
            $ddl$FOREIGN KEY (owner_user_id) REFERENCES public.users(id)$ddl$),
        (60, 'materials', 'materials_owner_user_id_fkey',
            $ddl$FOREIGN KEY (owner_user_id) REFERENCES public.users(id)$ddl$),
        (61, 'materials', 'materials_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id)$ddl$),
        (62, 'modules', 'modules_created_by_user_id_fkey',
            $ddl$FOREIGN KEY (created_by_user_id) REFERENCES public.users(id)$ddl$),
        (63, 'modules', 'modules_material_id_created_by_user_id_fkey',
            $ddl$FOREIGN KEY (material_id, created_by_user_id) REFERENCES public.materials(id, owner_user_id) ON DELETE CASCADE$ddl$),
        (64, 'modules', 'modules_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id)$ddl$),
        (65, 'catalog_materials', 'catalog_materials_type_check',
            $ddl$CHECK (type = ANY (ARRAY['text'::text, 'link'::text]))$ddl$),
        (66, 'catalog_materials', 'catalog_materials_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (67, 'catalog_materials', 'catalog_materials_title_check',
            $ddl$CHECK (length(btrim(title)) >= 1 AND length(btrim(title)) <= 200)$ddl$),
        (68, 'catalog_materials', 'catalog_materials_description_check',
            $ddl$CHECK (description IS NULL OR length(description) <= 500)$ddl$),
        (69, 'catalog_materials', 'catalog_materials_content_check',
            $ddl$CHECK (type = 'text'::text AND body IS NOT NULL AND length(btrim(body)) > 0 AND length(body) <= 100000 AND url IS NULL OR type = 'link'::text AND url IS NOT NULL AND length(url) <= 2048 AND url ~ '^https?://[^[:space:]]+$'::text AND body IS NULL)$ddl$),
        (70, 'catalog_materials', 'catalog_materials_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id)$ddl$),
        (71, 'catalog_material_favorites', 'catalog_material_favorites_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (72, 'catalog_material_favorites', 'catalog_material_favorites_material_id_fkey',
            $ddl$FOREIGN KEY (material_id) REFERENCES public.catalog_materials(id) ON DELETE CASCADE$ddl$),
        (73, 'user_topics', 'user_topics_user_id_position_key',
            $ddl$UNIQUE (user_id, "position")$ddl$),
        (74, 'user_topics', 'user_topics_position_check',
            $ddl$CHECK ("position" > 0)$ddl$),
        (75, 'user_topics', 'user_topics_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (76, 'user_topics', 'user_topics_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id) ON DELETE CASCADE$ddl$)
        ) AS definitions(ordinal, table_name, constraint_name, definition)
        ORDER BY ordinal
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conrelid = format('public.%I', constraint_record.table_name)::regclass
              AND conname = constraint_record.constraint_name
        ) THEN
            EXECUTE format('ALTER TABLE public.%I ADD CONSTRAINT %I %s',
                constraint_record.table_name, constraint_record.constraint_name,
                constraint_record.definition);
        END IF;
    END LOOP;
END
$$;

-- migrate:statement

-- Standalone index: answers_user_exercise_idx
CREATE INDEX IF NOT EXISTS answers_user_exercise_idx ON public.answers USING btree (user_id, exercise_id, created_at DESC);

-- migrate:statement

-- Standalone index: llm_answer_active_unique
CREATE UNIQUE INDEX IF NOT EXISTS llm_answer_active_unique ON public.llm_requests USING btree (answer_id) WHERE ((answer_id IS NOT NULL) AND (status = ANY (ARRAY['queued'::text, 'running'::text])));

-- migrate:statement

-- Standalone index: llm_expired_lease_idx
CREATE INDEX IF NOT EXISTS llm_expired_lease_idx ON public.llm_requests USING btree (lease_expires_at) WHERE (status = 'running'::text);

-- migrate:statement

-- Standalone index: llm_material_active_unique
CREATE UNIQUE INDEX IF NOT EXISTS llm_material_active_unique ON public.llm_requests USING btree (material_id) WHERE ((material_id IS NOT NULL) AND (status = ANY (ARRAY['queued'::text, 'running'::text])));

-- migrate:statement

-- Standalone index: llm_module_active_unique
CREATE UNIQUE INDEX IF NOT EXISTS llm_module_active_unique ON public.llm_requests USING btree (module_id) WHERE ((module_id IS NOT NULL) AND (status = ANY (ARRAY['queued'::text, 'running'::text])));

-- migrate:statement

-- Standalone index: llm_owner_idx
CREATE INDEX IF NOT EXISTS llm_owner_idx ON public.llm_requests USING btree (owner_user_id, created_at DESC);

-- migrate:statement

-- Standalone index: llm_queue_idx
CREATE INDEX IF NOT EXISTS llm_queue_idx ON public.llm_requests USING btree (available_at, created_at) WHERE (status = 'queued'::text);

-- migrate:statement

-- Standalone index: materials_owner_idx
CREATE INDEX IF NOT EXISTS materials_owner_idx ON public.materials USING btree (owner_user_id, created_at DESC);

-- migrate:statement

-- Standalone index: modules_catalog_idx
CREATE INDEX IF NOT EXISTS modules_catalog_idx ON public.modules USING btree (topic_id, difficulty) WHERE (status = 'ready'::text);

-- migrate:statement

-- Standalone index: modules_creator_idx
CREATE INDEX IF NOT EXISTS modules_creator_idx ON public.modules USING btree (created_by_user_id, created_at DESC);

-- migrate:statement

-- Standalone index: modules_material_idx
CREATE INDEX IF NOT EXISTS modules_material_idx ON public.modules USING btree (material_id) WHERE (material_id IS NOT NULL);

-- migrate:statement

-- Standalone index: users_email_unique
CREATE UNIQUE INDEX IF NOT EXISTS users_email_unique ON public.users USING btree (lower(btrim(email)));

-- migrate:statement

-- Guard function: guard_answer_write
CREATE OR REPLACE FUNCTION public.guard_answer_write()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE module_status text; module_owner bigint; module_visibility text;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.id <> OLD.id OR NEW.user_id <> OLD.user_id OR NEW.exercise_id <> OLD.exercise_id
            OR NEW.response IS DISTINCT FROM OLD.response OR NEW.request_key <> OLD.request_key THEN
            RAISE EXCEPTION 'submitted response is immutable; submit a new answer';
        END IF;
        IF OLD.status IN ('checked', 'skipped', 'self_review') AND NEW IS DISTINCT FROM OLD THEN
            RAISE EXCEPTION 'checked answer is immutable';
        END IF;
        RETURN NEW;
    END IF;
    SELECT m.status, m.created_by_user_id, m.visibility
        INTO module_status, module_owner, module_visibility
        FROM public.exercises e JOIN public.modules m ON m.id = e.module_id
        WHERE e.id = NEW.exercise_id FOR SHARE OF m;
    IF NOT FOUND OR module_status <> 'ready' THEN RAISE EXCEPTION 'answer requires a ready module'; END IF;
    IF module_visibility = 'private' AND module_owner IS DISTINCT FROM NEW.user_id THEN
        RAISE EXCEPTION 'private module belongs to another user';
    END IF;
    RETURN NEW;
END $function$;

-- migrate:statement

-- Guard function: guard_exercise_write
CREATE OR REPLACE FUNCTION public.guard_exercise_write()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE module_status text;
BEGIN
    IF TG_OP = 'DELETE' THEN
        SELECT status INTO module_status FROM public.modules WHERE id = OLD.module_id FOR UPDATE;
        IF FOUND AND module_status = 'ready' THEN
            RAISE EXCEPTION 'delete the whole published module, not one exercise';
        END IF;
        RETURN OLD; -- During whole-module cascade the parent is already removed.
    END IF;
    IF TG_OP = 'UPDATE' AND (NEW.id <> OLD.id OR NEW.module_id <> OLD.module_id) THEN
        RAISE EXCEPTION 'exercise identity and module are immutable';
    END IF;
    SELECT status INTO module_status FROM public.modules WHERE id = NEW.module_id FOR UPDATE;
    IF NOT FOUND OR module_status = 'ready' THEN
        RAISE EXCEPTION 'exercise requires an unpublished module';
    END IF;
    RETURN NEW;
END $function$;

-- migrate:statement

-- Guard function: guard_module_write
CREATE OR REPLACE FUNCTION public.guard_module_write()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE exercise_count integer; creator_role text;
BEGIN
    IF TG_OP = 'INSERT' AND NEW.status = 'ready' THEN
        RAISE EXCEPTION 'create a draft module before publication';
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF NEW.id <> OLD.id OR NEW.created_by_user_id IS DISTINCT FROM OLD.created_by_user_id
            OR NEW.material_id IS DISTINCT FROM OLD.material_id THEN
            RAISE EXCEPTION 'module identity and source are immutable';
        END IF;
        IF OLD.status = 'ready' AND NEW IS DISTINCT FROM OLD THEN
            RAISE EXCEPTION 'published module is immutable; create a copy';
        END IF;
    END IF;
    -- A NULL creator denotes an internally managed system/catalog module.
    -- Authorization for managing such modules is enforced by the admin service.
    IF NEW.visibility = 'public' AND NEW.created_by_user_id IS NOT NULL THEN
        SELECT role INTO creator_role FROM public.users WHERE id = NEW.created_by_user_id;
        IF creator_role IS NULL OR creator_role NOT IN ('teacher', 'admin') THEN
            RAISE EXCEPTION 'only a teacher or admin can create a public module';
        END IF;
    END IF;
    -- Публикация идёт после вставки упражнений и проверяет весь набор модуля.
    IF NEW.status = 'ready' THEN
        SELECT count(*) INTO exercise_count FROM public.exercises WHERE module_id = NEW.id;
        IF exercise_count < 2 THEN RAISE EXCEPTION 'module requires at least two exercises'; END IF;
        IF EXISTS (SELECT 1 FROM public.exercises WHERE module_id = NEW.id
            AND (answer_key = '{}'::jsonb OR length(btrim(explanation)) = 0)) THEN
            RAISE EXCEPTION 'published exercises require answer keys and explanations';
        END IF;
    END IF;
    RETURN NEW;
END $function$;

-- migrate:statement

-- Install guards once; CREATE OR REPLACE above updates their function bodies.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = 'public.answers'::regclass
          AND tgname = 'answers_write_guard'
          AND NOT tgisinternal
    ) THEN
        CREATE TRIGGER answers_write_guard BEFORE INSERT OR UPDATE ON public.answers FOR EACH ROW EXECUTE FUNCTION public.guard_answer_write();
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = 'public.exercises'::regclass
          AND tgname = 'exercises_write_guard'
          AND NOT tgisinternal
    ) THEN
        CREATE TRIGGER exercises_write_guard BEFORE INSERT OR DELETE OR UPDATE ON public.exercises FOR EACH ROW EXECUTE FUNCTION public.guard_exercise_write();
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = 'public.modules'::regclass
          AND tgname = 'modules_write_guard'
          AND NOT tgisinternal
    ) THEN
        CREATE TRIGGER modules_write_guard BEFORE INSERT OR UPDATE ON public.modules FOR EACH ROW EXECUTE FUNCTION public.guard_module_write();
    END IF;
END
$$;

-- migrate:statement

-- Standalone index: catalog_materials_topic_level_idx
CREATE INDEX IF NOT EXISTS catalog_materials_topic_level_idx ON public.catalog_materials USING btree (topic_id, level, id DESC);

-- migrate:statement

-- Standalone index: catalog_favorites_material_idx
CREATE INDEX IF NOT EXISTS catalog_favorites_material_idx ON public.catalog_material_favorites USING btree (material_id);

-- migrate:statement

-- Standalone index: user_topics_topic_idx
CREATE INDEX IF NOT EXISTS user_topics_topic_idx ON public.user_topics USING btree (topic_id);


-- migrate:statement
-- Открытые типы из заданий курса убраны: старое ограничение на 9 типов пересоздаётся
-- ниже на 7 типов. Если в course_exercises остались comprehension_question или
-- reasoning_question, повторное добавление упадёт: удалите такие задания заранее.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'public.course_exercises'::regclass
          AND conname = 'course_exercises_type_check'
          AND pg_get_constraintdef(oid) LIKE '%comprehension_question%'
    ) THEN
        ALTER TABLE public.course_exercises DROP CONSTRAINT course_exercises_type_check;
    END IF;
END
$$;

-- migrate:statement

-- Таблицы курса (course_*). Длины текстов проверяет код (пакет course), здесь только
-- допустимые значения и внешние ключи. Ключи на задания и темы без каскада: занятое
-- задание или тему удалить нельзя. Связи модуля удаляются вместе с ним.
DO $$
DECLARE
    constraint_record record;
BEGIN
    FOR constraint_record IN
        SELECT * FROM (VALUES
        (1, 'course_module_exercises', 'course_module_exercises_module_id_position_key',
            $ddl$UNIQUE (module_id, "position")$ddl$),
        (2, 'course_exercises', 'course_exercises_type_check',
            $ddl$CHECK (type = ANY (ARRAY['vocabulary_gap'::text, 'vocabulary_matching_translation'::text, 'vocabulary_matching_definition'::text, 'vocabulary_context_choice'::text, 'grammar_brackets'::text, 'grammar_tense'::text, 'grammar_word_order'::text]))$ddl$),
        (3, 'course_exercises', 'course_exercises_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (4, 'course_exercises', 'course_exercises_text_check',
            $ddl$CHECK (length(btrim(instruction)) > 0 AND length(btrim(question_text)) > 0 AND length(btrim(explanation)) > 0)$ddl$),
        (5, 'course_exercises', 'course_exercises_json_check',
            $ddl$CHECK (jsonb_typeof(content) = 'object'::text AND jsonb_typeof(answer_key) = 'object'::text)$ddl$),
        (6, 'course_modules', 'course_modules_title_check',
            $ddl$CHECK (length(btrim(title)) > 0)$ddl$),
        (7, 'course_modules', 'course_modules_level_from_check',
            $ddl$CHECK (level_from = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (8, 'course_modules', 'course_modules_level_to_check',
            $ddl$CHECK (level_to = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        -- Диапазон: один уровень или два соседних, level_from не выше level_to.
        (9, 'course_modules', 'course_modules_level_range_check',
            $ddl$CHECK (array_position(ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text], level_to) - array_position(ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text], level_from) BETWEEN 0 AND 1)$ddl$),
        (10, 'course_module_exercises', 'course_module_exercises_position_check',
            $ddl$CHECK ("position" > 0)$ddl$),
        (11, 'course_exercises', 'course_exercises_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id)$ddl$),
        (12, 'course_module_topics', 'course_module_topics_module_id_fkey',
            $ddl$FOREIGN KEY (module_id) REFERENCES public.course_modules(id) ON DELETE CASCADE$ddl$),
        (13, 'course_module_topics', 'course_module_topics_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id)$ddl$),
        (14, 'course_module_exercises', 'course_module_exercises_module_id_fkey',
            $ddl$FOREIGN KEY (module_id) REFERENCES public.course_modules(id) ON DELETE CASCADE$ddl$),
        (15, 'course_module_exercises', 'course_module_exercises_exercise_id_fkey',
            $ddl$FOREIGN KEY (exercise_id) REFERENCES public.course_exercises(id)$ddl$)
        ) AS definitions(ordinal, table_name, constraint_name, definition)
        ORDER BY ordinal
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conrelid = format('public.%I', constraint_record.table_name)::regclass
              AND conname = constraint_record.constraint_name
        ) THEN
            EXECUTE format('ALTER TABLE public.%I ADD CONSTRAINT %I %s',
                constraint_record.table_name, constraint_record.constraint_name,
                constraint_record.definition);
        END IF;
    END LOOP;
END
$$;

-- migrate:statement

-- Standalone index: course_exercises_topic_level_idx
CREATE INDEX IF NOT EXISTS course_exercises_topic_level_idx ON public.course_exercises USING btree (topic_id, level, id DESC);

-- migrate:statement

-- Standalone index: course_module_exercises_exercise_idx
CREATE INDEX IF NOT EXISTS course_module_exercises_exercise_idx ON public.course_module_exercises USING btree (exercise_id);

-- migrate:statement

-- Standalone index: course_module_topics_topic_idx
CREATE INDEX IF NOT EXISTS course_module_topics_topic_idx ON public.course_module_topics USING btree (topic_id);


-- migrate:statement

-- Программа пользователя и попытки по заданиям курса. Всё удаляется каскадом вместе
-- с пользователем или модулем, поэтому модуль по-прежнему можно удалить всегда.
-- Задание курса удалить нельзя, пока оно в модуле; попытки каскадом уходят вместе с ним.
DO $$
DECLARE
    constraint_record record;
BEGIN
    FOR constraint_record IN
        SELECT * FROM (VALUES
        (1, 'user_programs', 'user_programs_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (2, 'user_programs', 'user_programs_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (3, 'user_program_modules', 'user_program_modules_position_check',
            $ddl$CHECK ("position" > 0)$ddl$),
        (4, 'user_program_modules', 'user_program_modules_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (5, 'user_program_modules', 'user_program_modules_module_id_fkey',
            $ddl$FOREIGN KEY (module_id) REFERENCES public.course_modules(id) ON DELETE CASCADE$ddl$),
        (6, 'user_program_modules', 'user_program_modules_user_id_position_key',
            $ddl$UNIQUE (user_id, "position")$ddl$),
        (7, 'course_exercise_attempts', 'course_exercise_attempts_response_check',
            $ddl$CHECK (jsonb_typeof(response) = 'object'::text)$ddl$),
        (8, 'course_exercise_attempts', 'course_exercise_attempts_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (9, 'course_exercise_attempts', 'course_exercise_attempts_module_id_fkey',
            $ddl$FOREIGN KEY (module_id) REFERENCES public.course_modules(id) ON DELETE CASCADE$ddl$),
        (10, 'course_exercise_attempts', 'course_exercise_attempts_exercise_id_fkey',
            $ddl$FOREIGN KEY (exercise_id) REFERENCES public.course_exercises(id) ON DELETE CASCADE$ddl$)
        ) AS definitions(ordinal, table_name, constraint_name, definition)
        ORDER BY ordinal
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conrelid = format('public.%I', constraint_record.table_name)::regclass
              AND conname = constraint_record.constraint_name
        ) THEN
            EXECUTE format('ALTER TABLE public.%I ADD CONSTRAINT %I %s',
                constraint_record.table_name, constraint_record.constraint_name,
                constraint_record.definition);
        END IF;
    END LOOP;
END
$$;

-- migrate:statement

-- Standalone index: course_exercise_attempts_user_module_idx
CREATE INDEX IF NOT EXISTS course_exercise_attempts_user_module_idx ON public.course_exercise_attempts USING btree (user_id, module_id, exercise_id);

-- migrate:statement

-- Standalone index: user_program_modules_module_idx
CREATE INDEX IF NOT EXISTS user_program_modules_module_idx ON public.user_program_modules USING btree (module_id);

-- migrate:statement

-- Личный словарь пользователя (user_dictionary_words) для прогресса по уровням CEFR
-- и кривой забывания. При удалении темы или задания ссылка обнуляется, чтобы не терять выученные слова.
-- Профиль и уровень пользователя (users.level, user_profiles).
-- Строка профиля удаляется каскадом вместе с пользователем.
-- Таблицы адаптивного Placement Test (placement_questions, placement_sessions, placement_session_answers).
-- Уникальность placement_sessions.user_id обеспечивает однократное прохождение теста.
DO $$
DECLARE
    constraint_record record;
BEGIN
    FOR constraint_record IN
        SELECT * FROM (VALUES
        (1, 'user_dictionary_words', 'user_dictionary_words_user_id_normalized_word_key',
            $ddl$UNIQUE (user_id, normalized_word)$ddl$),
        (2, 'user_dictionary_words', 'user_dictionary_words_word_check',
            $ddl$CHECK (length(btrim(word)) >= 1 AND length(btrim(word)) <= 100)$ddl$),
        (3, 'user_dictionary_words', 'user_dictionary_words_normalized_word_check',
            $ddl$CHECK (length(btrim(normalized_word)) >= 1 AND normalized_word = lower(btrim(normalized_word)))$ddl$),
        (4, 'user_dictionary_words', 'user_dictionary_words_translation_check',
            $ddl$CHECK (translation IS NULL OR (length(btrim(translation)) >= 1 AND length(translation) <= 300))$ddl$),
        (5, 'user_dictionary_words', 'user_dictionary_words_definition_check',
            $ddl$CHECK (definition IS NULL OR (length(btrim(definition)) >= 1 AND length(definition) <= 500))$ddl$),
        (6, 'user_dictionary_words', 'user_dictionary_words_example_sentence_check',
            $ddl$CHECK (example_sentence IS NULL OR (length(btrim(example_sentence)) >= 1 AND length(example_sentence) <= 500))$ddl$),
        (7, 'user_dictionary_words', 'user_dictionary_words_note_check',
            $ddl$CHECK (note IS NULL OR (length(btrim(note)) >= 1 AND length(note) <= 500))$ddl$),
        (8, 'user_dictionary_words', 'user_dictionary_words_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (9, 'user_dictionary_words', 'user_dictionary_words_counters_check',
            $ddl$CHECK (repetitions >= 0 AND correct_count >= 0 AND wrong_count >= 0)$ddl$),
        (10, 'user_dictionary_words', 'user_dictionary_words_stability_days_check',
            $ddl$CHECK (stability_days > 0)$ddl$),
        (11, 'user_dictionary_words', 'user_dictionary_words_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (12, 'user_dictionary_words', 'user_dictionary_words_topic_id_fkey',
            $ddl$FOREIGN KEY (topic_id) REFERENCES public.topics(id) ON DELETE SET NULL$ddl$),
        (13, 'user_dictionary_words', 'user_dictionary_words_source_exercise_id_fkey',
            $ddl$FOREIGN KEY (source_exercise_id) REFERENCES public.exercises(id) ON DELETE SET NULL$ddl$),
        (14, 'user_dictionary_words', 'user_dictionary_words_source_course_exercise_id_fkey',
            $ddl$FOREIGN KEY (source_course_exercise_id) REFERENCES public.course_exercises(id) ON DELETE SET NULL$ddl$),
        (15, 'users', 'users_level_check',
            $ddl$CHECK (level IS NULL OR level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (16, 'user_profiles', 'user_profiles_daily_goal_minutes_check',
            $ddl$CHECK (daily_goal_minutes = ANY (ARRAY[15, 30, 60, 90]))$ddl$),
        (17, 'user_profiles', 'user_profiles_weekly_goal_minutes_check',
            $ddl$CHECK (weekly_goal_minutes = ANY (ARRAY[15, 30, 60, 90]))$ddl$),
        (18, 'user_profiles', 'user_profiles_difficulty_check',
            $ddl$CHECK (difficulty = ANY (ARRAY['adaptive'::text, 'easy'::text, 'hard'::text]))$ddl$),
        (19, 'user_profiles', 'user_profiles_language_variant_check',
            $ddl$CHECK (language_variant = ANY (ARRAY['US'::text, 'UK'::text]))$ddl$),
        (20, 'user_profiles', 'user_profiles_goals_check',
            $ddl$CHECK (jsonb_typeof(goals) = 'array'::text AND jsonb_array_length(goals) > 0)$ddl$),
        (21, 'user_profiles', 'user_profiles_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (22, 'placement_sessions', 'uni_placement_sessions_user_id',
            $ddl$UNIQUE (user_id)$ddl$),
        (23, 'placement_session_answers', 'placement_session_answers_session_id_step_key',
            $ddl$UNIQUE (session_id, step)$ddl$),
        (24, 'placement_questions', 'placement_questions_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (25, 'placement_questions', 'placement_questions_type_check',
            $ddl$CHECK (type = ANY (ARRAY['vocabulary_gap'::text, 'vocabulary_context_choice'::text, 'grammar_brackets'::text, 'grammar_tense'::text]))$ddl$),
        (26, 'placement_questions', 'placement_questions_text_check',
            $ddl$CHECK (length(btrim(instruction)) > 0 AND length(btrim(question_text)) > 0)$ddl$),
        (27, 'placement_questions', 'placement_questions_json_check',
            $ddl$CHECK (jsonb_typeof(content) = 'object'::text AND jsonb_typeof(answer_key) = 'object'::text)$ddl$),
        (28, 'placement_sessions', 'placement_sessions_status_check',
            $ddl$CHECK (status = ANY (ARRAY['in_progress'::text, 'completed'::text]))$ddl$),
        (29, 'placement_sessions', 'placement_sessions_current_level_check',
            $ddl$CHECK (current_level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (30, 'placement_sessions', 'placement_sessions_final_level_check',
            $ddl$CHECK (final_level IS NULL OR final_level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (31, 'placement_sessions', 'placement_sessions_completion_check',
            $ddl$CHECK ((status = 'completed'::text) = (final_level IS NOT NULL AND completed_at IS NOT NULL))$ddl$),
        (32, 'placement_sessions', 'placement_sessions_counters_check',
            $ddl$CHECK (total_questions BETWEEN 1 AND 30 AND answered_count >= 0 AND correct_count >= 0 AND correct_count <= answered_count)$ddl$),
        (33, 'placement_sessions', 'placement_sessions_current_question_exclusive_check',
            $ddl$CHECK (NOT (current_question_id IS NOT NULL AND current_course_exercise_id IS NOT NULL))$ddl$),
        (34, 'placement_session_answers', 'placement_session_answers_step_check',
            $ddl$CHECK (step > 0)$ddl$),
        (35, 'placement_session_answers', 'placement_session_answers_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (36, 'placement_session_answers', 'placement_session_answers_response_check',
            $ddl$CHECK (jsonb_typeof(response) = 'object'::text)$ddl$),
        (37, 'placement_sessions', 'placement_sessions_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (38, 'placement_sessions', 'placement_sessions_current_question_id_fkey',
            $ddl$FOREIGN KEY (current_question_id) REFERENCES public.placement_questions(id) ON DELETE SET NULL$ddl$),
        (39, 'placement_sessions', 'placement_sessions_current_course_exercise_id_fkey',
            $ddl$FOREIGN KEY (current_course_exercise_id) REFERENCES public.course_exercises(id) ON DELETE SET NULL$ddl$),
        (40, 'placement_session_answers', 'placement_session_answers_session_id_fkey',
            $ddl$FOREIGN KEY (session_id) REFERENCES public.placement_sessions(id) ON DELETE CASCADE$ddl$),
        (41, 'placement_session_answers', 'placement_session_answers_question_id_fkey',
            $ddl$FOREIGN KEY (placement_question_id) REFERENCES public.placement_questions(id) ON DELETE SET NULL$ddl$),
        (42, 'placement_session_answers', 'placement_session_answers_course_exercise_id_fkey',
            $ddl$FOREIGN KEY (course_exercise_id) REFERENCES public.course_exercises(id) ON DELETE SET NULL$ddl$)
        ) AS definitions(ordinal, table_name, constraint_name, definition)
        ORDER BY ordinal
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conrelid = format('public.%I', constraint_record.table_name)::regclass
              AND conname = constraint_record.constraint_name
        ) THEN
            EXECUTE format('ALTER TABLE public.%I ADD CONSTRAINT %I %s',
                constraint_record.table_name, constraint_record.constraint_name,
                constraint_record.definition);
        END IF;
    END LOOP;
END
$$;

-- migrate:statement

-- Standalone index: placement_questions_level_active_idx
CREATE INDEX IF NOT EXISTS placement_questions_level_active_idx ON public.placement_questions USING btree (level, id) WHERE (is_active = true);

-- migrate:statement

-- Standalone index: placement_session_answers_session_idx
CREATE INDEX IF NOT EXISTS placement_session_answers_session_idx ON public.placement_session_answers USING btree (session_id, step ASC);

-- migrate:statement

-- Standalone index: user_dictionary_words_user_level_idx
CREATE INDEX IF NOT EXISTS user_dictionary_words_user_level_idx ON public.user_dictionary_words USING btree (user_id, level, last_reviewed_at DESC);

-- migrate:statement

-- Standalone index: user_dictionary_words_user_reviewed_idx
CREATE INDEX IF NOT EXISTS user_dictionary_words_user_reviewed_idx ON public.user_dictionary_words USING btree (user_id, last_reviewed_at ASC);

-- migrate:statement

-- Standalone index: user_dictionary_words_user_topic_idx
CREATE INDEX IF NOT EXISTS user_dictionary_words_user_topic_idx ON public.user_dictionary_words USING btree (user_id, topic_id) WHERE (topic_id IS NOT NULL);

-- migrate:statement

-- Задание дня (daily_tasks, daily_task_items). Один набор на пользователя в день.
-- Ссылки на словарь, задания курса и банк вопросов обнуляются при удалении источника.
DO $$
DECLARE
    constraint_record record;
BEGIN
    FOR constraint_record IN
        SELECT * FROM (VALUES
        (1, 'daily_tasks', 'daily_tasks_user_id_task_date_key',
            $ddl$UNIQUE (user_id, task_date)$ddl$),
        (2, 'daily_task_items', 'daily_task_items_daily_task_id_position_key',
            $ddl$UNIQUE (daily_task_id, "position")$ddl$),
        (3, 'daily_tasks', 'daily_tasks_status_check',
            $ddl$CHECK (status = ANY (ARRAY['pending'::text, 'in_progress'::text, 'completed'::text]))$ddl$),
        (4, 'daily_tasks', 'daily_tasks_counters_check',
            $ddl$CHECK (total_items > 0 AND completed_items >= 0 AND completed_items <= total_items AND correct_items >= 0 AND correct_items <= completed_items)$ddl$),
        (5, 'daily_tasks', 'daily_tasks_completion_check',
            $ddl$CHECK ((status = 'completed'::text) = (completed_at IS NOT NULL AND completed_items = total_items))$ddl$),
        (6, 'daily_task_items', 'daily_task_items_position_check',
            $ddl$CHECK ("position" > 0)$ddl$),
        (7, 'daily_task_items', 'daily_task_items_source_check',
            $ddl$CHECK (source = ANY (ARRAY['dictionary_review'::text, 'course_exercise'::text, 'placement_bank'::text]))$ddl$),
        (8, 'daily_task_items', 'daily_task_items_level_check',
            $ddl$CHECK (level = ANY (ARRAY['A1'::text, 'A2'::text, 'B1'::text, 'B2'::text, 'C1'::text, 'C2'::text]))$ddl$),
        (9, 'daily_task_items', 'daily_task_items_text_check',
            $ddl$CHECK (length(btrim(instruction)) > 0 AND length(btrim(question_text)) > 0)$ddl$),
        (10, 'daily_task_items', 'daily_task_items_json_check',
            $ddl$CHECK (jsonb_typeof(content) = 'object'::text AND jsonb_typeof(answer_key) = 'object'::text AND (response IS NULL OR jsonb_typeof(response) = 'object'::text))$ddl$),
        (11, 'daily_task_items', 'daily_task_items_answered_check',
            $ddl$CHECK ((answered_at IS NULL) = (is_correct IS NULL) AND (answered_at IS NULL) = (response IS NULL))$ddl$),
        (12, 'daily_tasks', 'daily_tasks_user_id_fkey',
            $ddl$FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE$ddl$),
        (13, 'daily_task_items', 'daily_task_items_daily_task_id_fkey',
            $ddl$FOREIGN KEY (daily_task_id) REFERENCES public.daily_tasks(id) ON DELETE CASCADE$ddl$),
        (14, 'daily_task_items', 'daily_task_items_dictionary_word_id_fkey',
            $ddl$FOREIGN KEY (dictionary_word_id) REFERENCES public.user_dictionary_words(id) ON DELETE SET NULL$ddl$),
        (15, 'daily_task_items', 'daily_task_items_course_exercise_id_fkey',
            $ddl$FOREIGN KEY (course_exercise_id) REFERENCES public.course_exercises(id) ON DELETE SET NULL$ddl$),
        (16, 'daily_task_items', 'daily_task_items_placement_question_id_fkey',
            $ddl$FOREIGN KEY (placement_question_id) REFERENCES public.placement_questions(id) ON DELETE SET NULL$ddl$)
        ) AS definitions(ordinal, table_name, constraint_name, definition)
        ORDER BY ordinal
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conrelid = format('public.%I', constraint_record.table_name)::regclass
              AND conname = constraint_record.constraint_name
        ) THEN
            EXECUTE format('ALTER TABLE public.%I ADD CONSTRAINT %I %s',
                constraint_record.table_name, constraint_record.constraint_name,
                constraint_record.definition);
        END IF;
    END LOOP;
END
$$;

-- migrate:statement

-- Standalone index: daily_tasks_user_date_idx
CREATE INDEX IF NOT EXISTS daily_tasks_user_date_idx ON public.daily_tasks USING btree (user_id, task_date DESC);

-- migrate:statement

-- Standalone index: daily_task_items_task_pos_idx
CREATE INDEX IF NOT EXISTS daily_task_items_task_pos_idx ON public.daily_task_items USING btree (daily_task_id, "position" ASC);
