package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/km/university-analytics/internal/models"
	"github.com/km/university-analytics/internal/recommender"
	"github.com/km/university-analytics/internal/repository"
	"github.com/km/university-analytics/pkg/config"
)

type surveyStore interface {
	SaveFormResponse(context.Context, string, map[string]string, time.Time) (int, error)
	GetWebhookResponse(context.Context, int) (map[string]string, string, error)
}
type Handler struct {
	Repo        *repository.Repository
	Recommender *recommender.Recommender
	Cfg         *config.Config
	surveys     surveyStore
	simulations [2]simulationCache
}

func NewHandler(repo *repository.Repository, rec *recommender.Recommender, cfg *config.Config) *Handler {
	return &Handler{Repo: repo, Recommender: rec, Cfg: cfg, surveys: repo}
}

type WebhookPayload struct {
	Timestamp string         `json:"timestamp"`
	RowNumber int            `json:"rowNumber"`
	EventID   string         `json:"eventId"`
	Answers   map[string]any `json:"answers"`
}

func surveyReply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func surveyError(w http.ResponseWriter, status int, message string) {
	surveyReply(w, status, map[string]string{"error": message})
}
func readSurveyJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	d.UseNumber()
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		surveyError(w, 400, "Ожидался один JSON-объект размером до 128 КБ")
		return false
	}
	return true
}

func (h *Handler) FormWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		surveyError(w, 405, "Ожидается POST")
		return
	}
	if h.Cfg.WebhookSecret == "" {
		surveyError(w, 503, "Приём анкет не настроен")
		return
	}
	if !hmac.Equal([]byte(r.Header.Get("X-Webhook-Secret")), []byte(h.Cfg.WebhookSecret)) {
		surveyError(w, 401, "Не удалось проверить источник запроса")
		return
	}
	var payload WebhookPayload
	if !readSurveyJSON(w, r, &payload) {
		return
	}
	ts, err := time.Parse(time.RFC3339, payload.Timestamp)
	event := strings.TrimSpace(payload.EventID)
	if err != nil || len(event) > 256 || payload.RowNumber < 0 || (event == "" && payload.RowNumber == 0) {
		surveyError(w, 400, "Укажите timestamp в формате RFC3339 и eventId или положительный rowNumber")
		return
	}
	// A Forms response ID survives retries, timestamp normalization and sheet row moves.
	key := "event:" + event
	if event == "" {
		key = fmt.Sprintf("row:%d:%s", payload.RowNumber, ts.UTC().Format(time.RFC3339Nano))
	}
	a, err := surveyStrings(payload.Answers)
	if err == nil {
		_, err = models.ParseSurvey(a)
	}
	if err != nil {
		surveyError(w, 400, err.Error())
		return
	}
	id, err := h.surveys.SaveFormResponse(r.Context(), key, a, ts.UTC())
	if errors.Is(err, repository.ErrEventConflict) {
		surveyError(w, 409, "Под этим идентификатором уже сохранены другие ответы")
		return
	}
	if err != nil {
		surveyError(w, 500, "Не удалось сохранить анкету")
		return
	}
	surveyReply(w, 200, map[string]any{"status": "ok", "id": id, "response_token": h.responseToken(id, key)})
}

// The token is bound to the submission as well as the database ID so that
// restoring another set of rows cannot expose data via a recycled ID.
func (h *Handler) responseToken(id int, event string) string {
	mac := hmac.New(sha256.New, []byte(h.Cfg.WebhookSecret))
	fmt.Fprintf(mac, "survey-v1:%d:%s", id, event)
	return strconv.Itoa(id) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func surveyStrings(answers map[string]any) (map[string]string, error) {
	a := make(map[string]string, len(answers))
	for k, v := range answers {
		list, ok := v.([]any)
		if !ok {
			list = []any{v}
		}
		parts := make([]string, 0, len(list))
		for _, item := range list {
			switch value := item.(type) {
			case nil:
				continue
			case string:
				parts = append(parts, strings.TrimSpace(value))
			case json.Number:
				parts = append(parts, value.String())
			case bool:
				if value {
					parts = append(parts, "Да")
				} else {
					parts = append(parts, "Нет")
				}
			default:
				return nil, errors.New("Ответ должен содержать одно значение или список значений")
			}
		}
		a[k] = strings.Join(parts, ", ")
	}
	return models.NormalizeSurveyKeys(a)
}
