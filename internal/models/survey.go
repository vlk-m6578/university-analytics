package models

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Google Forms titles are also the keys consumed by the statistics package.
var surveyFields = map[string]string{
	"avg_score":            "Введите сумму баллов ЦТ и ЦЭ (0-300):",
	"avg_grade":            "Введите средний балл аттестата:",
	"city":                 "В каком городе Вы живёте?",
	"direction":            "Какое IT-направление вас интересует?",
	"study_format":         "Какой формат обучения Вам подходит?",
	"budget_importance":    "Насколько для Вас важно поступление на бюджетную форму обучения?",
	"dormitory_importance": "Насколько для Вас важно наличие общежития?",
	"distance_importance":  "Насколько для Вас важна близость ВУЗа к дому?",
	"benefits":             "Какие льготы или индивидуальные достижения у вас есть?",
	"gender":               "Ваш пол?",
	"age":                  "Ваш возраст?",
}

func folded(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), " ")), "ё", "е")
}

var surveyDashes = strings.NewReplacer("–", "-", "—", "-")

func questionKey(s string) string {
	return strings.TrimRight(surveyDashes.Replace(folded(s)), " ?:*")
}

var surveyTitles = func() map[string]string {
	titles := make(map[string]string, 2*len(surveyFields))
	for alias, title := range surveyFields {
		titles[alias] = title
		titles[questionKey(title)] = title
	}
	return titles
}()

// NormalizeSurveyKeys rejects ambiguous aliases instead of depending on map order.
func NormalizeSurveyKeys(in map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(in))
	for key, value := range in {
		key = strings.TrimSpace(key)
		if key == "_id" || key == "_timestamp" {
			continue
		}
		if key == "" || strings.HasPrefix(key, "_") {
			return nil, errors.New("Некорректное имя поля анкеты")
		}
		if title, ok := surveyTitles[questionKey(key)]; ok {
			key = title
		}
		if _, ok := out[key]; ok {
			return nil, errors.New("Поле анкеты указано дважды")
		}
		out[key] = strings.TrimSpace(value)
	}
	return out, nil
}

func NormalizeStudyFormat(s string) string {
	switch folded(s) {
	case "дневное", "дневной", "дневная", "очная", "очная (дневная)", "очный (дневной)", "очное (дневное)", "очное", "очный", "fulltime":
		return "fulltime"
	case "заочная", "заочный", "заочное", "parttime":
		return "parttime"
	case "дистанционная", "дистанционный", "дистанционное", "distance":
		return "distance"
	}
	return ""
}

func NormalizeDirection(s string) string {
	switch strings.ReplaceAll(folded(s), " ", "") {
	case "backend":
		return "Backend"
	case "frontend":
		return "Frontend"
	case "datascience":
		return "DataScience"
	case "devops":
		return "DevOps"
	case "mobile":
		return "Mobile"
	case "embedded":
		return "Embedded"
	}
	return ""
}

func (r RecommendRequest) TotalScore() float64 { return r.AvgScore + r.AvgGrade*10 }

// Optional per-student RT results (sum of three exams, 0-300, same scale as ЦТ+ЦЭ).
// Demo rows carry them as synthetic data. Real Google Forms rows do not have them.
const (
	RT1Field = "РТ-1 (сумма баллов, 0-300):"
	RT2Field = "РТ-2 (сумма баллов, 0-300):"
)

// HasRT reports whether both RT stages are known for the student.
func (r RecommendRequest) HasRT() bool { return r.RT1 != nil && r.RT2 != nil }

// ScoreWithRT mixes the declared exam sum with the mean of RT-1 and RT-2 using
// the same weight as the program thresholds. Without both stages or with a zero
// weight it equals TotalScore.
func (r RecommendRequest) ScoreWithRT(weight float64) float64 {
	if !r.HasRT() || !(weight > 0) {
		return r.TotalScore()
	}
	weight = math.Min(weight, 1)
	exam := (1-weight)*r.AvgScore + weight*(*r.RT1+*r.RT2)/2
	return exam + r.AvgGrade*10
}

// parseOptionalExam returns nil for a missing or invalid value instead of rejecting the survey.
func parseOptionalExam(s string) *float64 {
	score, ok := ParseExamScore(s)
	if !ok {
		return nil
	}
	v := float64(score)
	return &v
}

// ParseExamScore accepts the integral sum of three exams, including zero.
func ParseExamScore(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 1 || len(s) > 3 {
		return 0, false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, false
		}
	}
	score, _ := strconv.Atoi(s)
	if score > 300 {
		return 0, false
	}
	return score, true
}

func ParseSurvey(answers map[string]string) (RecommendRequest, error) {
	var r RecommendRequest
	a, err := NormalizeSurveyKeys(answers)
	if err != nil {
		return r, err
	}
	get := func(key string) string { return a[surveyFields[key]] }
	score, ok := ParseExamScore(get("avg_score"))
	if !ok {
		return r, errors.New("Сумма ЦТ и ЦЭ должна быть целым числом от 0 до 300")
	}
	r.AvgScore = float64(score)
	r.AvgGrade, err = strconv.ParseFloat(strings.ReplaceAll(get("avg_grade"), ",", "."), 64)
	if err != nil || math.IsNaN(r.AvgGrade) || r.AvgGrade < 0 || r.AvgGrade > 10 {
		return r, errors.New("Средний балл аттестата должен быть от 0 до 10")
	}
	r.StudyFormat = NormalizeStudyFormat(get("study_format"))
	if r.StudyFormat == "" {
		return r, errors.New("Неизвестная форма обучения")
	}
	r.Direction = NormalizeDirection(get("direction"))
	if get("direction") == "" {
		r.Direction = InferDirection(a)
	}
	if r.Direction == "" {
		return r, errors.New("Укажите направление обучения")
	}
	r.City = get("city")
	if r.City == "" || len([]rune(r.City)) > 120 {
		return r, errors.New("Укажите город проживания")
	}
	r.Age, r.Gender = get("age"), get("gender")
	r.RT1, r.RT2 = parseOptionalExam(a[RT1Field]), parseOptionalExam(a[RT2Field])
	for key, dst := range map[string]*int{"budget_importance": &r.BudgetImportance, "dormitory_importance": &r.DormitoryImportance, "distance_importance": &r.DistanceImportance} {
		v := get(key)
		*dst = 5
		if v != "" {
			*dst, err = strconv.Atoi(v)
			if err != nil || *dst < 1 || *dst > 10 {
				return r, fmt.Errorf("Важность параметра %s должна быть от 1 до 10", key)
			}
		}
	}
	b := folded(get("benefits"))
	r.Benefits = Benefits{
		GoldMedal:          strings.Contains(b, "золотая медаль"),
		SilverMedal:        strings.Contains(b, "серебряная медаль"),
		RepublicanOlympiad: strings.Contains(b, "республиканской олимпиады"),
		RegionalOlympiad:   strings.Contains(b, "областной олимпиады"),
		FirstSportsRank:    strings.Contains(b, "спортивн") && strings.Contains(b, "разряд"),
		UniversityDiploma:  strings.Contains(b, "диплом универсиады") || strings.Contains(b, "университетской олимпиады"),
	}
	return r, nil
}
