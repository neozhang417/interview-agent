package dao

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/bytedance/sonic"

	"interview-agent/internal/entity"
)

type InterviewDAO struct{ db *sql.DB }

func NewInterviewDAO(db *sql.DB) *InterviewDAO { return &InterviewDAO{db: db} }

// SaveInterviewRecord 保存面试记录
func (s *InterviewDAO) SaveInterviewRecord(ctx context.Context, userID string, record entity.InterviewRecord, report *entity.EvaluationReport, plan *entity.ReviewPlan) error {
	reportJSON, err := sonic.ConfigStd.MarshalToString(report)
	if err != nil {
		return err
	}
	reviewPlanJSON, err := sonic.ConfigStd.MarshalToString(plan)
	if err != nil {
		return err
	}
	query := `INSERT INTO interview_records (user_id, session_id, position, overall_score, report_json, review_plan_json)
		VALUES (?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			overall_score = VALUES(overall_score),
			report_json = VALUES(report_json),
			review_plan_json = VALUES(review_plan_json)`

	_, err = s.db.ExecContext(ctx, query, userID, record.SessionID, record.Position, record.OverallScore, reportJSON, reviewPlanJSON)
	return err
}

func loadInterviewHistory(ctx context.Context, db *sql.DB, userID string) ([]entity.InterviewRecord, error) {
	histQuery := `SELECT session_id, position, overall_score, created_at,
			IF(JSON_VALID(report_json), JSON_EXTRACT(report_json, '$.topics'), NULL)
		FROM interview_records WHERE user_id = ? ORDER BY created_at DESC LIMIT 20`
	rows, err := db.QueryContext(ctx, histQuery, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []entity.InterviewRecord
	for rows.Next() {
		var rec entity.InterviewRecord
		var topics []byte
		if err := rows.Scan(&rec.SessionID, &rec.Position, &rec.OverallScore, &rec.Date, &topics); err != nil {
			return nil, err
		}
		if len(topics) > 0 {
			_ = json.Unmarshal(topics, &rec.Topics)
		}
		history = append(history, rec)
	}

	return history, rows.Err()
}
