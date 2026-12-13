package handlers

import (
	"github.com/km/university-analytics/internal/statistics"
	"math"
	"sort"
	"strconv"
	"strings"
)

type bucket struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func distribution(rows []map[string]string, key string, allowed ...string) []bucket {
	counts := map[string]int{}
	for _, row := range rows {
		v := strings.TrimSpace(row[key])
		if v == "" {
			continue
		}
		label := "Другое"
		for _, s := range allowed {
			if strings.EqualFold(s, v) {
				label = s
				break
			}
		}
		counts[label]++
	}
	out := []bucket{}
	for name, count := range counts {
		out = append(out, bucket{name, count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Name < out[j].Name
		}
		return out[i].Count > out[j].Count
	})
	return out
}
func average(sum, n int) *float64 {
	if n == 0 {
		return nil
	}
	m := math.Round(10*float64(sum)/float64(n)) / 10
	return &m
}
func summary(rows []map[string]string) map[string]any {
	var ages, na, scores, ns int
	var latest *string
	for _, row := range rows {
		if age, err := strconv.Atoi(row["Ваш возраст?"]); err == nil && age >= 10 && age <= 100 {
			ages += age
			na++
		}
		if score, ok := statistics.ParseExamScore(row["Введите сумму баллов ЦТ и ЦЭ (0-300):"]); ok {
			scores += score
			ns++
		}
		if s := row["_timestamp"]; s != "" && (latest == nil || s > *latest) {
			latest = &s
		}
	}
	return map[string]any{
		"count": len(rows), "mean_age": average(ages, na), "mean_score": average(scores, ns), "updated_at": latest,
		"gender":    distribution(rows, "Ваш пол?", "Мужской", "Женский"),
		"formats":   distribution(rows, "Какой формат обучения Вам подходит?", "Очный (дневной)", "Заочный", "Дистанционный", "Дневной", "fulltime", "parttime", "distance"),
		"languages": distribution(rows, "Какой язык программирования Вам ближе?", "Python", "JavaScript/TypeScript", "Go / Java / C#", "Swift / Kotlin", "C / C++", "Bash / Python (автоматизация, скрипты)"),
	}
}
