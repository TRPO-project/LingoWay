package database

import (
	"fmt"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"

	"gorm.io/gorm"
)

// seedCatalog даёт каждой стартовой теме текст, который можно открыть в генераторе.
// Не заносим примеры в каталог работающего проекта, даже если администратор
// удалил из него все карточки.
func seedCatalog(tx *gorm.DB) error {
	var inUse bool
	if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM catalog_materials) OR EXISTS (SELECT 1 FROM users)").Scan(&inUse).Error; err != nil {
		return fmt.Errorf("check starter catalog: %w", err)
	}
	if inUse {
		return nil
	}
	var all []topics.Topic
	if err := tx.Find(&all).Error; err != nil {
		return err
	}
	for _, topic := range all {
		example, ok := starterTexts[topic.Slug]
		if !ok {
			continue
		}
		entry := topics.CatalogMaterial{
			TopicID: topic.ID, Level: example.level, Type: models.CatalogText,
			Title: example.title, Description: &example.description, Body: &example.body,
		}
		if err := tx.Create(&entry).Error; err != nil {
			return fmt.Errorf("seed catalog %s: %w", topic.Slug, err)
		}
	}
	return nil
}

var starterTexts = map[string]struct {
	level                    models.CEFRLevel
	title, description, body string
}{
	"it": {"B1", "A bug in the calendar", "Почему встреча в приложении сдвинулась на час?",
		"On Monday, Sam opened the team calendar and noticed that every meeting started an hour late. The office clock was right, so he checked the settings on his phone. It still showed the time zone of the city he had visited last week. After he changed the setting, all the meetings moved back to their usual times. He wrote a short guide for his colleagues who often travel."},
	"aviation": {"B2", "The quiet shift", "Ночная работа в аэропорту перед утренними рейсами.",
		"While the last passengers were collecting their luggage, a maintenance crew was preparing to inspect the runway. The airport had scheduled a short closure between the final arrival and the first departure. A technician noticed that two lights were unusually dim and replaced them before dawn. By the time the morning crew arrived, the inspection report was complete and the runway had reopened on schedule."},
	"travel": {"A2", "A different way home", "Поездка на автобусе после дождя.",
		"Maya usually walks home from the market. Last Saturday it started to rain, so she took the bus. She sat by the window and saw a small park behind the station. There was a lake and a path around it. The next day she went back with her brother. They walked around the lake and had lunch under a tree."},
	"business": {"C1", "The shorter meeting", "Как небольшая команда сократила время совещаний.",
		"When a design studio cut its weekly meeting in half, several employees feared that important decisions would be rushed. Instead, the team began circulating proposals a day in advance, allowing colleagues to flag disagreements in writing. Routine updates disappeared from the agenda. Although preparation took slightly longer, the time saved by twelve people more than offset that cost. The studio retained a longer monthly session for proposals that warranted extended debate."},
	"medicine": {"B1", "A map of the clinic", "Как волонтёры помогли посетителям находить кабинеты.",
		"Many visitors to the new clinic had trouble finding the right floor. A group of volunteers asked patients which signs were confusing. They discovered that several departments had similar names. The volunteers drew a map with a different colour and symbol for each floor. A week later, the receptionist reported that fewer people were asking for directions and more patients were arriving on time."},
	"science": {"B2", "Two windows", "Почему результаты школьного опыта оказались неоднозначными.",
		"A class planted identical seeds in pots beside two windows. The plants facing south grew faster, and the students initially attributed the difference to sunlight. Then someone noticed a heater under the southern window. Because the temperature varied as well as the light, the class could not draw a firm conclusion. For their second experiment, they moved all the pots into one room and used lamps to control the amount of light."},
	"music": {"A1", "Our small band", "Знакомство с участниками группы.",
		"My name is Leo. I play the guitar. My sister Anna sings, and our friend Ben plays the drums. We meet at my house on Fridays. We play three songs after school. My dad likes our music. He sits in the kitchen and listens. On Sunday we play for our friends in the park."},
	"cinema": {"C2", "A silence on screen", "Как одно монтажное решение меняет смысл финала.",
		"The director had initially intended the closing scene to settle the dispute beyond doubt. Yet the more often she watched the rough cut, the less convincing its neatly phrased reconciliation seemed. On an impulse, she asked the editor to end the film just as the estranged brothers drew breath to speak. What might have passed for an evasive ending acquired, in the context of their earlier reticence, the force of a tentative promise."},
	"sport": {"A2", "The first race", "Подготовка к первому забегу.",
		"Ella wanted to run in a school race in May. In March she started training with her friend Alex. They ran in the park twice a week. At first Ella stopped after ten minutes, but in April she could run for half an hour. On the day of the race she finished fifth. She was happy because she ran the whole way."},
	"games": {"B1", "A rule that changed the game", "Как авторы настольной игры научили игроков сотрудничать.",
		"Four friends designed a board game about building a town. In the first version, players collected as many coins as possible. Nobody wanted to spend coins on roads, so the town stayed small. The friends added a rule that rewarded everyone when two streets met. During the next game, players began sharing their plans and built a town twice as large as before."},
}
