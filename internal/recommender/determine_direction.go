package recommender

import "github.com/km/university-analytics/internal/models"

// DetermineDirection keeps compatibility with the earlier survey API. Free-form
// responses stay on this server even when a legacy API key is configured.
func DetermineDirection(answers map[string]string, _ string) []string {
	a, err := models.NormalizeSurveyKeys(answers)
	if err != nil {
		return nil
	}
	if dir := models.NormalizeDirection(a["Какое IT-направление вас интересует?"]); dir != "" {
		return []string{dir}
	}
	if dir := models.InferDirection(a); dir != "" {
		return []string{dir}
	}
	return nil
}
