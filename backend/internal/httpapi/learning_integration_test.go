package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lingoway/internal/config"
	"lingoway/internal/database"
	"lingoway/internal/generation"
	"lingoway/internal/materials"
	"lingoway/internal/models/llm"
	"lingoway/internal/testdb"
)

// Стенд проходит через настоящий роутер, JWT, транзакции GORM и PostgreSQL.
// Все обращения к LLM обслуживает локальный HTTP-сервер теста.
type apiSession struct {
	t      *testing.T
	router http.Handler
	token  string
}

func (s apiSession) call(method, path, body string, status int, dest any, key ...string) {
	s.t.Helper()
	req := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if len(key) > 0 {
		req.Header.Set("Idempotency-Key", key[0])
	}
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	if rec.Code != status {
		s.t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, status, rec.Body.String())
	}
	if dest != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
			s.t.Fatalf("%s: %v", path, err)
		}
	}
}

func (s apiSession) register(email string) apiSession {
	s.t.Helper()
	var result AuthResponse
	s.call("POST", "/auth/register", fmt.Sprintf(`{"email":%q,"password":"test-pass","name":"Student"}`, email), 201, &result)
	if result.Token == "" || result.User.ID == 0 {
		s.t.Fatal("no session after registration")
	}
	s.token = result.Token
	return s
}

func TestLearningFlowPostgres(t *testing.T) {
	tx := testdb.Open(t)
	t.Setenv("JWT_SECRET", "local-httptest-only")
	// Воспроизводим ограничение предыдущей версии в тестовой транзакции.
	if err := tx.Exec(`ALTER TABLE answers DROP CONSTRAINT answers_status_check,
        ADD CONSTRAINT answers_status_check CHECK (status IN ('pending', 'checked', 'failed'))`).Error; err != nil {
		t.Fatal(err)
	}
	// Повторная миграция обновляет старый CHECK и не дублирует данные.
	if err := database.Migrate(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	var check string
	if err := tx.Raw(`SELECT pg_get_constraintdef(oid) FROM pg_constraint
        WHERE conrelid = 'public.answers'::regclass AND conname='answers_status_check'`).Scan(&check).Error; err != nil || !strings.Contains(check, "self_review") || !strings.Contains(check, "skipped") {
		t.Fatalf("answer statuses were not migrated: %s (%v)", check, err)
	}
	guest := apiSession{t: t, router: NewRouter(tx)}
	guest.call("GET", "/me", "", 401, nil)
	student := guest.register("learner@example.invalid")
	student.call("GET", "/admin/dashboard", "", 403, nil)
	var catalog struct{ Items []struct{ ID int64 } }
	student.call("GET", "/catalog/materials", "", 200, &catalog)
	if len(catalog.Items) != 10 {
		t.Fatalf("starter catalog size %d", len(catalog.Items))
	}
	card := fmt.Sprintf("/catalog/materials/%d", catalog.Items[0].ID)
	student.call("PUT", card+"/favorite", "", 204, nil)
	student.call("GET", "/catalog/materials?favorite=true", "", 200, &catalog)
	if len(catalog.Items) != 1 {
		t.Fatal("favorite missing")
	}
	student.call("DELETE", card+"/favorite", "", 204, nil)
	student.call("POST", "/me/program", "{}", 409, nil)
	var topics struct{ Items []struct{ ID int64 } }
	student.call("GET", "/topics", "", 200, &topics)
	if len(topics.Items) != 10 {
		t.Fatalf("expected 10 topics, got %d", len(topics.Items))
	}
	student.call("PUT", "/me/topics", fmt.Sprintf(`{"topic_ids":[%d]}`, topics.Items[0].ID), 200, nil)

	// Сервер отсекает слишком длинный список до поиска ответов в БД.
	tooMany := make([]int, 31)
	for i := range tooMany {
		tooMany[i] = i + 1
	}
	body, _ := json.Marshal(map[string]any{"answer_ids": tooMany})
	student.call("POST", "/placement-test/finish", string(body), 422, nil)

	var step placementSessionStepResponse
	student.call("POST", "/placement-test/start", "{}", 201, &step)
	const choice = `{"format":"single_choice","choice_id":"c1"}`
	for i := 0; !step.Completed; i++ {
		if step.Question == nil || i >= 30 {
			t.Fatalf("invalid step %d", i)
		}
		body := fmt.Sprintf(`{"question_id":%d,"response":%s}`, step.Question.ID, choice)
		step = placementSessionStepResponse{}
		student.call("POST", "/placement-test/answer", body, 200, &step)
	}
	var plan programResponse
	student.call("POST", "/me/program", "{}", 200, &plan)
	if len(plan.Units) == 0 || plan.Units[0].Status != "in_progress" {
		t.Fatalf("no first lesson: %+v", plan)
	}
	path := fmt.Sprintf("/lessons/%d/exercises", plan.Units[0].LessonID)
	var page struct{ Items []lessonExerciseResponse }
	student.call("GET", path, "", 200, &page)
	if len(page.Items) != 3 {
		t.Fatalf("got %d starter exercises", len(page.Items))
	}
	for _, ex := range page.Items {
		var result struct{ Feedback string }
		student.call("POST", fmt.Sprintf("%s/%d/answers", path, ex.ID), `{"response":`+choice+"}", 201, &result)
		if result.Feedback == "" {
			t.Fatal("missing feedback")
		}
	}
	student.call("GET", "/me/program", "", 200, &plan)
	if plan.ProgressPercent <= 0 || plan.Units[0].Status != "done" {
		t.Fatalf("no progress: %+v", plan)
	}
	var words struct{ Items []dictionaryWordResponse }
	student.call("GET", "/me/dictionary/words", "", 200, &words)
	if len(words.Items) != 3 {
		t.Fatalf("dictionary size %d", len(words.Items))
	}
	student.call("GET", "/me/dashboard", "", 200, nil)
	student.call("GET", "/me/progress", "", 200, nil)
	var task dailyTaskResponse
	student.call("GET", "/me/daily-task", "", 200, &task)
	if len(task.Items) != 5 {
		t.Fatalf("daily task size %d", len(task.Items))
	}
	for _, item := range task.Items {
		if item.Source == "course_exercise" {
			dailyPath := fmt.Sprintf("/me/daily-task/items/%d/answer", item.ID)
			student.call("POST", dailyPath, `{"response":`+choice+"}", 200, nil)
			student.call("POST", dailyPath, `{"response":`+choice+"}", 409, nil)
			return
		}
	}
	t.Fatal("daily task should include a course exercise")
}

func TestPersonalGenerationHTTPPostgres(t *testing.T) {
	t.Run("manual", func(t *testing.T) { testPersonalGeneration(t, false) })
	t.Run("background", func(t *testing.T) { testPersonalGeneration(t, true) })
}

func testPersonalGeneration(t *testing.T, background bool) {
	tx := testdb.Open(t)
	t.Setenv("JWT_SECRET", "local-httptest-only")
	replies := []string{`{"level":"A2"}`, `{"exercises":[
        {"type":"vocabulary_gap","instruction":"Выберите слово","question_text":"We ___ books.","content":{"format":"single_choice","options":[{"id":"a","text":"read"},{"id":"b","text":"sleep"},{"id":"c","text":"fly"},{"id":"d","text":"walk"}]},"answer_key":{"correct_choice_id":"a"},"explanation":"Читаем книги."},
        {"type":"grammar_tense","instruction":"Выберите время","question_text":"Yesterday I ___ a book.","content":{"format":"single_choice","options":[{"id":"a","text":"bought"},{"id":"b","text":"buy"},{"id":"c","text":"will buy"},{"id":"d","text":"am buying"}]},"answer_key":{"correct_choice_id":"a"},"explanation":"Вчера, Past Simple."}
    ]}`}
	var callCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := callCount.Add(1) - 1
		if int(i) >= len(replies) {
			t.Error("unexpected model request")
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": replies[i]}}}})
	}))
	defer server.Close()
	model, err := generation.NewChatCompletionClient(config.LLMConfig{
		BaseURL: server.URL, Model: "test", APIKeys: []string{"test"}, Timeout: 5 * time.Second, PollInterval: time.Second, MaxAttempts: 1,
	}, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	prep := materials.NewMaterialService(tx, model)
	gen := materials.NewModuleGenerationService(tx, model)
	guest := apiSession{t: t, router: NewRouter(tx, RouterOptions{MaterialService: prep, ModuleGenerationService: gen})}
	guest.call("POST", "/auth/register", `{"name":"Guest","email":"Shared-Materials@lingoway.invalid","password":"testing"}`, 400, nil)
	owner := guest.register("owner@example.invalid")
	other := guest.register("other@example.invalid")
	const key = "2d050964-0691-4094-a666-9069b829a952"
	var topicID int64
	if err := tx.Raw("SELECT id FROM topics ORDER BY id LIMIT 1").Scan(&topicID).Error; err != nil {
		t.Fatal(err)
	}
	const text = `{"kind":"text","title":"Books","text":"We read books. Yesterday I bought a book."}`
	payload := text
	if background {
		payload = strings.TrimSuffix(text, "}") + fmt.Sprintf(`,"module_plan":{"topic_id":%d,"difficulty":"auto","count":2,"types":["vocabulary_gap","grammar_tense"]}}`, topicID)
		owner.call("POST", "/materials", strings.Replace(payload, "auto", "B4", 1), 422, nil, key)
		owner.call("POST", "/materials", strings.Replace(payload, `"count":2`, `"count":1`, 1), 422, nil, key)
	}
	var source struct {
		Material materialResponse
		Request  llmRequestResponse `json:"llm_request"`
	}
	owner.call("POST", "/materials", payload, 202, &source, key)
	if source.Material.ModuleID != nil || source.Material.ModuleRequestID != nil {
		t.Fatal("module linked before preparation")
	}
	if background {
		owner.call("POST", "/materials", text, 409, nil, key)
		owner.call("POST", "/materials", strings.Replace(payload, "auto", "A2", 1), 409, nil, key)
		owner.call("POST", "/materials", strings.Replace(payload, `"vocabulary_gap","grammar_tense"`, `"grammar_tense","vocabulary_gap"`, 1), 409, nil, key)
	}
	opts := materials.LLMWorkerOptions{LLMRequestTimeout: 5 * time.Second, MaxAttempts: 1}
	if ok, err := materials.NewPreparationWorker(prep, opts).ProcessNextPreparationRequest(t.Context()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	path := fmt.Sprintf("/materials/%d", source.Material.ID)
	other.call("GET", path, "", 404, nil)
	guest.call("GET", path, "", 404, nil)
	bad := guest
	bad.token = "invalid"
	bad.call("GET", path, "", 401, nil)
	other.call("GET", fmt.Sprintf("/llm-requests/%d", source.Request.ID), "", 404, nil)
	var prepared materialResponse
	owner.call("GET", path, "", 200, &prepared)
	if prepared.Level == nil || *prepared.Level != "A2" {
		t.Fatalf("unexpected assessment %+v", prepared)
	}
	var moduleID int64
	if background {
		if prepared.ModuleID == nil || prepared.ModuleRequestID == nil || prepared.ExtractedText == nil || *prepared.ExtractedText != "We read books. Yesterday I bought a book." {
			t.Fatalf("missing background details: %+v", prepared)
		}
		moduleID = *prepared.ModuleID
		jobPath := fmt.Sprintf("/llm-requests/%d", *prepared.ModuleRequestID)
		other.call("GET", jobPath, "", 404, nil)
		var job llmRequestResponse
		owner.call("GET", jobPath, "", 200, &job)
		if job.Status != "queued" || job.Operation != "generate_module" || job.ModuleID == nil || *job.ModuleID != moduleID {
			t.Fatalf("unexpected background job: %+v", job)
		}
	} else {
		if prepared.ModuleID != nil || prepared.ModuleRequestID != nil {
			t.Fatal("unexpected automatic generation")
		}
		plan := fmt.Sprintf(`{"title":"Books","topic_id":%d,"difficulty":"A2","count":2,"types":["vocabulary_gap","grammar_tense"]}`, topicID)
		var created struct{ Module generatedModuleResponse }
		owner.call("POST", path+"/modules", strings.Replace(plan, "A2", "auto", 1), 422, nil, key)
		owner.call("POST", path+"/modules", plan, 202, &created, key)
		moduleID = created.Module.ID
	}
	if ok, err := materials.NewModuleGenerationWorker(gen, opts).ProcessNextModuleGenerationRequest(t.Context()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	mod := fmt.Sprintf("/modules/%d", moduleID)
	var module generatedModuleResponse
	owner.call("GET", mod, "", 200, &module)
	if module.Status != "ready" || module.Difficulty != "A2" || module.Title != "Books" || module.TopicID != topicID {
		t.Fatalf("unexpected generated module: %+v", module)
	}
	var page struct{ Items []map[string]any }
	owner.call("GET", mod+"/exercises", "", 200, &page)
	if len(page.Items) != 2 {
		t.Fatal("missing exercises")
	}
	for _, item := range page.Items {
		if item["answer_key"] != nil || item["explanation"] != nil {
			t.Fatal("answer leaked")
		}
	}
	body := fmt.Sprintf(`{"answers":[{"exercise_id":%v,"choice_id":"a"},{"exercise_id":%v,"choice_id":"b"}]}`, page.Items[0]["id"], page.Items[1]["id"])
	other.call("POST", mod+"/results", body, 404, nil, key)
	owner.call("POST", mod+"/results", body, 400, nil, "invalid")
	for range 2 {
		var review struct{ Items []materials.ExerciseReview }
		owner.call("POST", mod+"/results", body, 200, &review, key)
		if len(review.Items) != 2 || review.Items[0].Status != "correct" || review.Items[1].Status != "incorrect" {
			t.Fatalf("unexpected review %+v", review)
		}
	}
	owner.call("POST", mod+"/results", `{"answers":[]}`, 409, nil, key)
	var ids []int64
	if err := tx.Model(&llm.Answer{}).Where("response->>'attempt_key' = ?", key).Pluck("id", &ids).Error; err != nil || len(ids) != 2 {
		t.Fatalf("duplicate/missing answers: %v %v", ids, err)
	}
	finish, _ := json.Marshal(map[string]any{"answer_ids": ids})
	owner.call("POST", "/placement-test/finish", string(finish), 404, nil)
	var status placementStatusResponse
	owner.call("GET", "/placement-test/status", "", 200, &status)
	if status.Completed || status.Level != nil {
		t.Fatal("practice changed placement")
	}
}

// Проверяем, что ранее выданный JWT учитывает текущие права и блокировку.
// Все изменения учётных записей и каталога откатываются вместе с тестом.
func TestAdminFlowPostgres(t *testing.T) {
	tx := testdb.Open(t)
	t.Setenv("JWT_SECRET", "local-admin-test-only")
	guest := apiSession{t: t, router: NewRouter(tx)}
	guest.call("POST", "/auth/register", `{"name":"   ","email":"student@example.invalid","password":"testing"}`, 400, nil)
	guest.call("POST", "/auth/register", fmt.Sprintf(`{"name":%q,"email":"student@example.invalid","password":"testing"}`, strings.Repeat("я", 101)), 400, nil)
	admin := guest.register("admin@example.invalid")
	student := guest.register("student@example.invalid")
	if err := tx.Exec("UPDATE users SET role='admin' WHERE email='admin@example.invalid'").Error; err != nil {
		t.Fatal(err)
	}
	var login AuthResponse
	const credentials = `{"email":"student@example.invalid","password":"test-pass"}`
	guest.call("POST", "/auth/login", credentials, 200, &login)
	if login.Token == "" || login.User.ID == 0 {
		t.Fatal("missing user or token")
	}
	userPath := fmt.Sprintf("/admin/users/%d", login.User.ID)
	admin.call("PATCH", userPath, `{"is_blocked":true}`, 200, nil)
	student.call("GET", "/me", "", 403, nil)
	student.call("GET", "/materials/1", "", 403, nil)
	guest.call("POST", "/auth/login", credentials, 403, nil)
	admin.call("PATCH", userPath, `{"is_blocked":false}`, 200, nil)
	student.call("GET", "/me", "", 200, nil)
	student.call("GET", "/admin/users", "", 403, nil)

	var topic, card struct{ ID int64 }
	admin.call("POST", "/admin/topics", `{"slug":"library","name":"Книги"}`, 201, &topic)
	topicPath := fmt.Sprintf("/admin/topics/%d", topic.ID)
	admin.call("POST", "/admin/catalog/materials", fmt.Sprintf(`{"topic_id":%d,"level":"A2","type":"text","title":"Library","body":"We read books."}`, topic.ID), 201, &card)
	cardPath := fmt.Sprintf("/catalog/materials/%d", card.ID)
	student.call("GET", cardPath, "", 200, nil)
	student.call("PUT", cardPath+"/favorite", "", 204, nil)
	admin.call("DELETE", "/admin"+cardPath, "", 204, nil)
	student.call("GET", cardPath, "", 404, nil)
	admin.call("DELETE", topicPath, "", 204, nil)
	guest.call("POST", "/auth/register", `{"name":"Student","email":"STUDENT@example.invalid","password":"test-pass"}`, 409, nil)
}
