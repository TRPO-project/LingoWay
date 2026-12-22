package database

import (
	"fmt"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"

	"gorm.io/gorm"
)

// seedPlacementQuestions наполняет пустой банк вопросов Placement Test стартовым
// набором из 18 заданий (по 3 на каждый уровень CEFR A1–C2).
func seedPlacementQuestions(tx *gorm.DB) error {
	var count int64
	if err := tx.Model(&topics.PlacementQuestion{}).Count(&count).Error; err != nil {
		return fmt.Errorf("count placement questions: %w", err)
	}
	if count > 0 {
		return nil
	}
	initial := initialPlacementQuestions()
	if err := tx.Create(&initial).Error; err != nil {
		return fmt.Errorf("seed placement questions: %w", err)
	}
	return nil
}

func initialPlacementQuestions() []topics.PlacementQuestion {
	return []topics.PlacementQuestion{
		// --- A1 ---
		{
			Level:        models.LevelA1,
			Type:         models.ExerciseGrammarBrackets,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "I ___ a student.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"am"},{"id":"c2","text":"is"},{"id":"c3","text":"are"},{"id":"c4","text":"be"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "С местоимением I используется форма am.",
			IsActive:     true,
		},
		{
			Level:        models.LevelA1,
			Type:         models.ExerciseGrammarTense,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "She ___ coffee every morning.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"drink"},{"id":"c2","text":"drinks"},{"id":"c3","text":"drinking"},{"id":"c4","text":"drank"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c2"}`),
			Explanation:  "В Present Simple для 3-го лица единственного числа добавляется -s.",
			IsActive:     true,
		},
		{
			Level:        models.LevelA1,
			Type:         models.ExerciseVocabularyGap,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "We sleep in the ___.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"kitchen"},{"id":"c2","text":"garden"},{"id":"c3","text":"bedroom"},{"id":"c4","text":"garage"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c3"}`),
			Explanation:  "Bedroom означает спальня.",
			IsActive:     true,
		},
		// --- A2 ---
		{
			Level:        models.LevelA2,
			Type:         models.ExerciseGrammarTense,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "We ___ to Paris last summer.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"go"},{"id":"c2","text":"went"},{"id":"c3","text":"have gone"},{"id":"c4","text":"going"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c2"}`),
			Explanation:  "Last summer указывает на завершённое действие в прошлом — Past Simple (went).",
			IsActive:     true,
		},
		{
			Level:        models.LevelA2,
			Type:         models.ExerciseGrammarBrackets,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "This book is ___ than the one I read yesterday.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"interesting"},{"id":"c2","text":"more interesting"},{"id":"c3","text":"most interesting"},{"id":"c4","text":"interestinger"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c2"}`),
			Explanation:  "Сравнительная степень многосложных прилагательных образуется с more.",
			IsActive:     true,
		},
		{
			Level:        models.LevelA2,
			Type:         models.ExerciseVocabularyContextChoice,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "Don't forget to take an umbrella — the weather ___ says it will rain.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"forecast"},{"id":"c2","text":"receipt"},{"id":"c3","text":"ticket"},{"id":"c4","text":"address"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "Weather forecast означает прогноз погоды.",
			IsActive:     true,
		},
		// --- B1 ---
		{
			Level:        models.LevelB1,
			Type:         models.ExerciseGrammarTense,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "I ___ in this company since 2021.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"work"},{"id":"c2","text":"worked"},{"id":"c3","text":"have worked"},{"id":"c4","text":"will work"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c3"}`),
			Explanation:  "С предлогом since для действия, начавшегося в прошлом и продолжающегося сейчас, используется Present Perfect.",
			IsActive:     true,
		},
		{
			Level:        models.LevelB1,
			Type:         models.ExerciseGrammarBrackets,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "If it ___ tomorrow, we will cancel the picnic.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"rains"},{"id":"c2","text":"will rain"},{"id":"c3","text":"rained"},{"id":"c4","text":"would rain"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "В First Conditional после if используется Present Simple.",
			IsActive:     true,
		},
		{
			Level:        models.LevelB1,
			Type:         models.ExerciseVocabularyContextChoice,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "The manager asked us to ___ the deadline by two days.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"extend"},{"id":"c2","text":"pretend"},{"id":"c3","text":"attend"},{"id":"c4","text":"intend"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "Extend a deadline означает продлить срок сдачи.",
			IsActive:     true,
		},
		// --- B2 ---
		{
			Level:        models.LevelB2,
			Type:         models.ExerciseGrammarTense,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "By the time we arrived at the station, the train ___.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"already left"},{"id":"c2","text":"has already left"},{"id":"c3","text":"had already left"},{"id":"c4","text":"was already leaving"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c3"}`),
			Explanation:  "Для действия, завершившегося раньше другого момента в прошлом, используется Past Perfect.",
			IsActive:     true,
		},
		{
			Level:        models.LevelB2,
			Type:         models.ExerciseGrammarBrackets,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "She wishes she ___ more time to prepare for the interview.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"has"},{"id":"c2","text":"had"},{"id":"c3","text":"will have"},{"id":"c4","text":"would have had"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c2"}`),
			Explanation:  "После wish для сожаления о настоящем используется Past Simple (had).",
			IsActive:     true,
		},
		{
			Level:        models.LevelB2,
			Type:         models.ExerciseVocabularyContextChoice,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "Despite the initial setbacks, the team remained ___ to finishing the release on time.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"committed"},{"id":"c2","text":"reluctant"},{"id":"c3","text":"indifferent"},{"id":"c4","text":"hesitant"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "Committed to означает приверженный цели и решительно настроенный.",
			IsActive:     true,
		},
		// --- C1 ---
		{
			Level:        models.LevelC1,
			Type:         models.ExerciseGrammarBrackets,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "Not only ___ the presentation, but he also answered every technical question.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"he delivered"},{"id":"c2","text":"did he deliver"},{"id":"c3","text":"he did deliver"},{"id":"c4","text":"delivered he"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c2"}`),
			Explanation:  "После отрицательного наречия Not only в начале предложения требуется инверсия (did he deliver).",
			IsActive:     true,
		},
		{
			Level:        models.LevelC1,
			Type:         models.ExerciseGrammarTense,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "Had I known about the traffic jam, I ___ an earlier train.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"would take"},{"id":"c2","text":"took"},{"id":"c3","text":"would have taken"},{"id":"c4","text":"had taken"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c3"}`),
			Explanation:  "Инвертированный Third Conditional (Had I known...) требует would have + V3 в главной части.",
			IsActive:     true,
		},
		{
			Level:        models.LevelC1,
			Type:         models.ExerciseVocabularyContextChoice,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "The new regulations were introduced to ___ the environmental impact of shipping.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"mitigate"},{"id":"c2","text":"aggravate"},{"id":"c3","text":"instigate"},{"id":"c4","text":"proliferate"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "Mitigate означает смягчить, уменьшить негативное воздействие.",
			IsActive:     true,
		},
		// --- C2 ---
		{
			Level:        models.LevelC2,
			Type:         models.ExerciseGrammarBrackets,
			Instruction:  "Выберите правильный вариант.",
			QuestionText: "Scarcely ___ the contract when the client requested a major revision.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"we had signed"},{"id":"c2","text":"had we signed"},{"id":"c3","text":"did we signed"},{"id":"c4","text":"have we signed"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c2"}`),
			Explanation:  "Конструкция Scarcely + had + подлежащее + V3 ... when выражает немедленное следование событий в прошлом.",
			IsActive:     true,
		},
		{
			Level:        models.LevelC2,
			Type:         models.ExerciseVocabularyContextChoice,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "Her speech was praised for its ___ — she conveyed the entire strategy in under five minutes.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"brevity"},{"id":"c2","text":"verbosity"},{"id":"c3","text":"ambiguity"},{"id":"c4","text":"redundancy"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "Brevity означает краткость и лаконичность изложения.",
			IsActive:     true,
		},
		{
			Level:        models.LevelC2,
			Type:         models.ExerciseVocabularyGap,
			Instruction:  "Выберите подходящее по смыслу слово.",
			QuestionText: "The committee reached a unanimous decision, rendering any further debate ___.",
			Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"moot"},{"id":"c2","text":"lucid"},{"id":"c3","text":"cogent"},{"id":"c4","text":"tenable"}]}`),
			AnswerKey:    models.JSON(`{"correct_choice_id":"c1"}`),
			Explanation:  "Render something moot означает сделать вопрос/спор утратившим практический смысл.",
			IsActive:     true,
		},
	}
}
