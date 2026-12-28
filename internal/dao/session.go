package dao

import (
	"context"
	"database/sql"
)

type SessionDAO struct{ db *sql.DB }

func NewSessionDAO(db *sql.DB) *SessionDAO { return &SessionDAO{db: db} }

// SaveSession 保存会话数据到 MySQL
func (s *SessionDAO) SaveSession(ctx context.Context, sessionID string, data []byte) error {
	query := `INSERT INTO sessions (session_id, user_id, session_data, updated_at)
		VALUES (?, '', ?, NOW())
		ON DUPLICATE KEY UPDATE session_data = VALUES(session_data), updated_at = NOW()`

	_, err := s.db.ExecContext(ctx, query, sessionID, string(data))
	return err
}

// LoadSession 从 MySQL 加载会话数据
func (s *SessionDAO) LoadSession(ctx context.Context, sessionID string) ([]byte, error) {
	query := `SELECT session_data FROM sessions WHERE session_id = ?`

	var data string
	err := s.db.QueryRowContext(ctx, query, sessionID).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []byte(data), nil
}
