package repository

import (
	"context"

	"github.com/km/university-analytics/internal/prediction"
)

// Only the two admissions pages use this scope. Recommendations keep the full directory.
const admissionsScope = `s.study_format = 'fulltime' AND u.name IN ('БГУ','БГУИР','БНТУ')`

type AnnualResult struct {
	Year        int      `json:"year"`
	Budget      *float64 `json:"pass_score"`
	Partial     *float64 `json:"partial_score"`
	Paid        *float64 `json:"paid_score"`
	PaidPartial *float64 `json:"paid_partial_score"`
	URL         string   `json:"source_url"`
	Label       string   `json:"source_name"`
	Note        string   `json:"note"`
	PaidURL     string   `json:"paid_url,omitempty"`
	PaidLabel   string   `json:"paid_name,omitempty"`
	PaidNote    string   `json:"paid_note,omitempty"`
}
type CatalogEntry struct {
	prediction.Specialty
	City    string         `json:"city"`
	Budget  *int           `json:"catalog_budget"`
	Paid    *int           `json:"catalog_paid"`
	Results []AnnualResult `json:"results"`
}

// Catalog reads one snapshot. Only full budget thresholds enter prediction history.
// Snapshot values from the original directory have no year and remain separate.
func (r *Repository) Catalog(ctx context.Context, year int, demo bool) ([]CatalogEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
 WITH history AS (
   SELECT specialty_id,year,pass_score,partial_score,p.paid_score,p.paid_partial_score,
          coalesce(d.source_url,''),coalesce(d.source_name,''),coalesce(d.note,''),
          coalesce(p.source_url,''),coalesce(p.source_name,''),coalesce(p.note,'')
   FROM admission_history h FULL JOIN admission_sources d USING(specialty_id,year)
   FULL JOIN admission_paid p USING(specialty_id,year)
   WHERE year >= $2
 ), rt AS (
   SELECT specialty_id,max(avg_score) FILTER (WHERE rt_number=1) AS rt1,
     max(avg_score) FILTER (WHERE rt_number=2) AS rt2, bool_or(synthetic) AS synthetic
   FROM rt_results WHERE year=$1 AND ($3 OR NOT synthetic)
   GROUP BY specialty_id HAVING bool_and(synthetic)=bool_or(synthetic)
 )
 SELECT s.id,u.id,u.name,u.city,s.name,coalesce(s.direction,''),coalesce(s.study_format,''),
 NULLIF(s.pass_score_budget,0),NULLIF(s.pass_score_paid,0),
 rt.rt1,rt.rt2,coalesce(rt.synthetic,false),h.*
 FROM specialties s JOIN universities u ON u.id=s.university_id
 LEFT JOIN history h ON h.specialty_id=s.id LEFT JOIN rt ON rt.specialty_id=s.id
 WHERE `+admissionsScope+`
 ORDER BY s.id,h.year`, year, prediction.FirstYear, demo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []CatalogEntry{}
	for rows.Next() {
		var e CatalogEntry
		var id, y *int
		var a AnnualResult
		var url, label, note, paidURL, paidLabel, paidNote *string
		if err := rows.Scan(&e.ID, &e.UniversityID, &e.University, &e.City, &e.Name, &e.Direction, &e.StudyFormat,
			&e.Budget, &e.Paid, &e.RT1, &e.RT2, &e.Synthetic, &id, &y, &a.Budget, &a.Partial, &a.Paid, &a.PaidPartial, &url, &label, &note, &paidURL, &paidLabel, &paidNote); err != nil {
			return nil, err
		}
		if len(entries) == 0 || entries[len(entries)-1].ID != e.ID {
			e.RTYear = year
			e.History = []prediction.YearScore{}
			e.Results = []AnnualResult{}
			entries = append(entries, e)
		}
		if y == nil {
			continue
		}
		a.Year = *y
		a.URL, a.Label, a.Note, a.PaidURL, a.PaidLabel, a.PaidNote = *url, *label, *note, *paidURL, *paidLabel, *paidNote
		current := &entries[len(entries)-1]
		current.Results = append(current.Results, a)
		if a.Budget != nil {
			current.History = append(current.History, prediction.YearScore{Year: *y, Score: *a.Budget})
		}
	}
	return entries, rows.Err()
}

func (r *Repository) Ready(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `SELECT event_key,synthetic,paid_partial_score FROM form_responses,universities,specialties,cities,admission_history,admission_sources,admission_paid,rt_results LIMIT 0`)
	return err
}

func (r *Repository) CityNames(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT name FROM cities WHERE lat IS NOT NULL AND lon IS NOT NULL ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
