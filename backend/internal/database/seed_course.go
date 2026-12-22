package database

import (
	"encoding/json"
	"fmt"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"

	"gorm.io/gorm"
)

// Стартовый курс независим от банка входного теста. У каждого вопроса одна
// тема, у модуля до трёх. Порядок вариантов при выдаче меняет ProgramService.
type starterQuestion struct {
	topic       string
	text        string
	options     [4]string
	correct     int // индекс с нуля
	explanation string
}

type starterLesson struct {
	title     string
	from, to  models.CEFRLevel
	questions []starterQuestion
}

// seedCourse пропускает даже частично заполненный курс. В базах с изменённым
// справочником пропускает целиком уроки, для которых не хватает тем.
func seedCourse(tx *gorm.DB) error {
	var populated bool
	if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM course_modules) OR EXISTS (SELECT 1 FROM course_exercises)").Scan(&populated).Error; err != nil {
		return err
	}
	if populated {
		return nil
	}

	var all []topics.Topic
	if err := tx.Find(&all).Error; err != nil {
		return err
	}
	ids := make(map[string]int64, len(all))
	for _, topic := range all {
		ids[topic.Slug] = topic.ID
	}
	for _, lesson := range starterLessons {
		if err := insertStarterLesson(tx, lesson, ids); err != nil {
			return fmt.Errorf("seed course %q: %w", lesson.title, err)
		}
	}
	return nil
}

func insertStarterLesson(tx *gorm.DB, lesson starterLesson, ids map[string]int64) error {
	for _, q := range lesson.questions {
		if ids[q.topic] == 0 {
			return nil
		}
	}
	module := topics.CourseModule{Title: lesson.title, LevelFrom: lesson.from, LevelTo: lesson.to}
	if err := tx.Create(&module).Error; err != nil {
		return err
	}
	linked := map[int64]bool{}
	for i, q := range lesson.questions {
		topicID := ids[q.topic]
		if !linked[topicID] {
			link := topics.CourseModuleTopic{ModuleID: module.ID, TopicID: topicID}
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
			linked[topicID] = true
		}
		level := lesson.from
		if i > 0 {
			level = lesson.to
		}
		exercise, err := q.exercise(topicID, level)
		if err != nil {
			return err
		}
		if err := tx.Create(&exercise).Error; err != nil {
			return err
		}
		link := topics.CourseModuleExercise{ModuleID: module.ID, ExerciseID: exercise.ID, Position: i + 1}
		if err := tx.Create(&link).Error; err != nil {
			return err
		}
	}
	return nil
}

func (q starterQuestion) exercise(topicID int64, level models.CEFRLevel) (topics.CourseExercise, error) {
	options := make([]map[string]string, len(q.options))
	for i, text := range q.options {
		options[i] = map[string]string{"id": fmt.Sprintf("c%d", i+1), "text": text}
	}
	content, err := json.Marshal(map[string]any{"format": "single_choice", "options": options})
	if err != nil {
		return topics.CourseExercise{}, err
	}
	key, err := json.Marshal(map[string]string{"correct_choice_id": options[q.correct]["id"]})
	if err != nil {
		return topics.CourseExercise{}, err
	}
	return topics.CourseExercise{
		TopicID: topicID, Level: level, Type: models.ExerciseVocabularyGap,
		Instruction:  "Выберите слово или выражение, которое подходит по смыслу.",
		QuestionText: q.text, Content: content, AnswerKey: key, Explanation: q.explanation,
	}, nil
}

var starterLessons = []starterLesson{
	{"В аэропорту", "A1", "A2", []starterQuestion{
		{"travel", "I pack my clothes in a ___ before a trip.", [4]string{"ticket", "suitcase", "map", "key"}, 1, "Suitcase означает «чемодан»."},
		{"aviation", "The pilot is ready. Our plane will ___ in five minutes and fly to Rome.", [4]string{"take off", "check in", "get off", "turn down"}, 0, "Take off означает «взлетать»."},
		{"travel", "I need a room for two nights. Can I make a ___?", [4]string{"journey", "station", "reservation", "platform"}, 2, "Make a reservation означает «забронировать»."},
	}},
	{"Изменение маршрута", "B1", "B2", []starterQuestion{
		{"travel", "The train was full, so we had to find an alternative ___ to the coast.", [4]string{"route", "fare", "luggage", "arrival"}, 0, "Route означает «маршрут», fare — стоимость поездки."},
		{"aviation", "Heavy snow forced the crew to ___ the flight to a different airport.", [4]string{"board", "divert", "depart", "delay"}, 1, "Divert a flight означает перенаправить рейс в другой аэропорт."},
		{"travel", "Our policy covers the cost of overnight ___ if a flight is cancelled.", [4]string{"sightseeing", "customs", "boarding", "accommodation"}, 3, "Overnight accommodation — жильё для ночёвки."},
	}},
	{"Правила перелётов", "C1", "C2", []starterQuestion{
		{"aviation", "The regulator may ___ the entire fleet until all safety checks are complete.", [4]string{"ground", "steer", "taxi", "launch"}, 0, "To ground a fleet означает временно запретить полёты всех самолётов парка."},
		{"travel", "The operator disclaimed all ___ for losses arising from events beyond its control.", [4]string{"leverage", "liability", "leniency", "likelihood"}, 1, "Disclaim liability означает отказаться от ответственности за ущерб."},
		{"aviation", "Crews must follow the published procedure unless ___ circumstances warrant a deviation.", [4]string{"prevailing", "subsidiary", "extenuating", "concluding"}, 2, "Extenuating circumstances — обстоятельства, оправдывающие отступление от правил."},
	}},
	{"Рабочее место", "A1", "A2", []starterQuestion{
		{"it", "I use a ___ to type words on my computer.", [4]string{"desk", "speaker", "keyboard", "lamp"}, 2, "Keyboard — клавиатура для набора текста."},
		{"business", "Everyone in the team will discuss the plan at our Monday ___.", [4]string{"receipt", "price", "meeting", "office chair"}, 2, "At a meeting означает «на собрании»."},
		{"it", "Please ___ your work before you turn off the computer or you may lose it.", [4]string{"lose", "save", "forget", "break"}, 1, "Save your work — сохранить свою работу."},
	}},
	{"Запуск продукта", "B1", "B2", []starterQuestion{
		{"business", "We have to finish by Friday. That is the ___.", [4]string{"income", "budget", "salary", "deadline"}, 3, "Deadline — крайний срок."},
		{"it", "The latest software ___ fixes a bug in the payment screen.", [4]string{"update", "outage", "shortcut", "printer"}, 0, "Software update — обновление программы."},
		{"business", "We reduced the price to attract customers and increase our market ___.", [4]string{"expense", "share", "receipt", "loan"}, 1, "Market share означает «доля рынка»."},
	}},
	{"Переговоры и риски", "C1", "C2", []starterQuestion{
		{"business", "The deal is ___ on regulatory approval. Without it, neither party can proceed.", [4]string{"averse", "immune", "contingent", "exempt"}, 2, "Contingent on означает «зависящий от выполнения условия»."},
		{"it", "The engineers introduced redundancy to ___ the risk of a complete outage.", [4]string{"mitigate", "incur", "compound", "underwrite"}, 0, "Mitigate a risk означает снизить риск."},
		{"business", "A carefully worded ___ allowed the supplier to withdraw without penalty.", [4]string{"turnover", "outlay", "dividend", "opt-out clause"}, 3, "An opt-out clause — пункт договора, дающий право отказаться от участия."},
	}},
	{"Вечер с друзьями", "A1", "A2", []starterQuestion{
		{"music", "I like to ___ songs with my friends.", [4]string{"sing", "draw", "cook", "wear"}, 0, "Sing a song означает «петь песню»."},
		{"cinema", "We bought two ___ to see the new film.", [4]string{"cameras", "tickets", "actors", "screens"}, 1, "Buy tickets — купить билеты."},
		{"games", "Wait for your ___ before you roll the dice.", [4]string{"noise", "picture", "turn", "box"}, 2, "Your turn означает «твой ход»."},
	}},
	{"Впечатления от премьеры", "B1", "B2", []starterQuestion{
		{"cinema", "I knew the story because I had read the book the film was ___ on.", [4]string{"based", "filled", "borrowed", "set"}, 0, "Be based on — быть основанным на чём-либо."},
		{"music", "The crowd called the band back on stage for an ___.", [4]string{"interval", "audition", "encore", "overture"}, 2, "An encore — дополнительное выступление на бис."},
		{"games", "Solving the puzzle will ___ a hidden level and let you play it.", [4]string{"postpone", "unlock", "disable", "erase"}, 1, "Unlock a level — открыть доступ к уровню."},
	}},
	{"Художественные приёмы", "C1", "C2", []starterQuestion{
		{"cinema", "The opening scene subtly ___ the betrayal that occurs in the final act.", [4]string{"recounts", "foreshadows", "resolves", "rewinds"}, 1, "Foreshadow — заранее намекать на дальнейшее событие."},
		{"music", "A repeated musical phrase associated with a particular character is a ___.", [4]string{"cadence", "rehearsal", "leitmotif", "recital"}, 2, "Leitmotif — повторяющаяся музыкальная тема, связанная с образом или идеей."},
		{"games", "With neither side able to gain ground, the match had reached a ___.", [4]string{"windfall", "head start", "breakthrough", "stalemate"}, 3, "Stalemate — тупиковая ситуация, в которой ни одна сторона не может продвинуться."},
	}},
	{"Движение и здоровье", "A1", "A2", []starterQuestion{
		{"sport", "We play football with a ___.", [4]string{"book", "ball", "plate", "cup"}, 1, "Ball означает «мяч»."},
		{"medicine", "The nurse used a thermometer to check my ___.", [4]string{"height", "weight", "temperature", "name"}, 2, "A thermometer измеряет температуру."},
		{"science", "We used a ___ to measure the length of a pencil.", [4]string{"clock", "mirror", "ruler", "scale"}, 2, "Ruler — линейка."},
	}},
	{"Тренировки и исследования", "B1", "B2", []starterQuestion{
		{"sport", "The coach asked us to ___ before the race by jogging slowly.", [4]string{"give up", "sit down", "miss out", "warm up"}, 3, "Warm up означает «размяться»."},
		{"science", "The researchers repeated the experiment to see if they could ___ the results.", [4]string{"replicate", "discard", "predict", "overlook"}, 0, "Replicate the results — воспроизвести результаты."},
		{"medicine", "The doctor asked me to describe my ___, including a cough and a headache.", [4]string{"prescriptions", "symptoms", "remedies", "appointments"}, 1, "Symptoms — признаки заболевания."},
	}},
	{"Оценка доказательств", "C1", "C2", []starterQuestion{
		{"science", "A much larger sample is needed to draw a reliable ___ from these observations.", [4]string{"premise", "inference", "assumption", "variable"}, 1, "Draw an inference — сделать вывод из наблюдений."},
		{"medicine", "The new trial failed to ___ the claim that the treatment outperformed a placebo.", [4]string{"administer", "prescribe", "substantiate", "diagnose"}, 2, "Substantiate a claim — подкрепить утверждение доказательствами."},
		{"sport", "The panel found no evidence of wrongdoing and fully ___ the athlete.", [4]string{"implicated", "reprimanded", "indicted", "exonerated"}, 3, "Exonerate — снять обвинения, признать невиновным."},
	}},
}
