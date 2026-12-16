package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ErrDuplicateUser 用户名已存在（MySQL duplicate entry）
var ErrDuplicateUser = errors.New("dao: duplicate user")

// UserDAO 用户表数据访问
type UserDAO struct {
	db *sql.DB
}

// NewUserDAO 创建用户数据访问对象
func NewUserDAO(db *sql.DB) *UserDAO {
	return &UserDAO{db: db}
}

// Migrate 自动创建用户表
func (d *UserDAO) Migrate(ctx context.Context) error {
	query := `CREATE TABLE IF NOT EXISTS users (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		username VARCHAR(64) NOT NULL UNIQUE,
		password_hash VARCHAR(256) NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`
	if _, err := d.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("dao: migrate users: %w", err)
	}
	return nil
}

// Create 新增用户
func (d *UserDAO) Create(ctx context.Context, username, passwordHash string) error {
	_, err := d.db.ExecContext(ctx,
		"INSERT INTO users (username, password_hash) VALUES (?, ?)",
		username, passwordHash,
	)
	if err != nil {
		if isDuplicateEntry(err) {
			return ErrDuplicateUser
		}
		return fmt.Errorf("dao: insert user: %w", err)
	}
	return nil
}

// GetPasswordHash 查询用户密码哈希；用户不存在时返回 sql.ErrNoRows
func (d *UserDAO) GetPasswordHash(ctx context.Context, username string) (string, error) {
	var hash string
	err := d.db.QueryRowContext(ctx,
		"SELECT password_hash FROM users WHERE username = ?",
		username,
	).Scan(&hash)
	if err != nil {
		return "", err
	}
	return hash, nil
}

func isDuplicateEntry(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "Duplicate entry") ||
		strings.Contains(err.Error(), "duplicate key"))
}
