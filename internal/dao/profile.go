package dao

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/bytedance/sonic"

	"interview-agent/internal/entity"
)

type ProfileDAO struct{ db *sql.DB }

func NewProfileDAO(db *sql.DB) *ProfileDAO { return &ProfileDAO{db: db} }

// SaveProfile 保存用户画像到 MySQL
func (s *ProfileDAO) SaveProfile(ctx context.Context, profile *entity.UserProfile) error {
	skillJSON, err := sonic.ConfigStd.Marshal(profile.SkillLevel)
	if err != nil {
		return err
	}
	weakJSON, err := sonic.ConfigStd.Marshal(profile.WeakPoints)
	if err != nil {
		return err
	}

	query := `INSERT INTO user_profiles (user_id, name, skill_level, weak_points, updated_at)
		VALUES (?, ?, ?, ?, NOW())
		ON DUPLICATE KEY UPDATE
			name = VALUES(name),
			skill_level = VALUES(skill_level),
			weak_points = VALUES(weak_points),
			updated_at = NOW()`

	_, err = s.db.ExecContext(ctx, query, profile.UserID, profile.Name, skillJSON, weakJSON)
	return err
}

// LoadProfile 从 MySQL 加载用户画像
func (s *ProfileDAO) LoadProfile(ctx context.Context, userID string) (*entity.UserProfile, error) {
	query := `SELECT user_id, name, skill_level, weak_points, updated_at FROM user_profiles WHERE user_id = ?`

	var (
		profile  entity.UserProfile
		skillRaw []byte
		weakRaw  []byte
	)

	err := s.db.QueryRowContext(ctx, query, userID).Scan(
		&profile.UserID, &profile.Name, &skillRaw, &weakRaw, &profile.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if len(skillRaw) > 0 {
		_ = json.Unmarshal(skillRaw, &profile.SkillLevel)
	}
	if profile.SkillLevel == nil {
		profile.SkillLevel = make(map[string]string)
	}
	if len(weakRaw) > 0 {
		_ = json.Unmarshal(weakRaw, &profile.WeakPoints)
	}

	profile.InterviewHist, err = loadInterviewHistory(ctx, s.db, userID)
	return &profile, err
}
