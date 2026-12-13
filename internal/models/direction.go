package models

import "strings"

// InferDirection only uses local answers. A tie requires an explicit choice.
func InferDirection(answers map[string]string) string {
	scores := map[string]int{}
	weights := map[string]int{
		"С чем Вы уже знакомы?":                     2,
		"Кем Вы работаете или стажируетесь?":        5,
		"Какой самый большой проект Вы уже делали?": 4,
		"С чем Вам интереснее работать?":            5,
		"Какую задачу Вы бы выбрали?":               5,
		"Какой язык программирования Вам ближе?":    4,
	}
	terms := map[string][]string{
		"Frontend":    {"frontend", "html", "css", "javascript", "typescript", "react", "vue", "сайт", "лендинг", "ui", "верстка"},
		"DataScience": {"data sci", "datascience", "python", "статистик", "модел", "данны", "csv", "excel", "график"},
		"DevOps":      {"devops", "sre", "docker", "linux", "bash", "сервер", "сети", "ci/cd", "командная строка"},
		"Backend":     {"backend", "sql", "api", "базу данных", "архитектур", "бизнес-логик", "telegram бота", "go / java", "c#"},
		"Mobile":      {"mobile", "kotlin", "swift", "ios", "android", "мобильное приложение", "xcode"},
		"Embedded":    {"embedded", "iot", "c++", "gpio", "arduino", "микроконтроллер", "прошивк", "робот"},
	}
	for q, weight := range weights {
		a := folded(answers[q])
		if a == "" {
			continue
		}
		for dir, words := range terms {
			if dir == "DataScience" && (strings.Contains(a, "базу данных") || strings.Contains(a, "bash")) {
				continue
			}
			for _, word := range words {
				if strings.Contains(a, word) {
					scores[dir] += weight
					break
				}
			}
		}
	}
	best, max := "", 0
	for dir, v := range scores {
		if v > max {
			best, max = dir, v
		} else if v == max {
			best = ""
		}
	}
	return best
}
