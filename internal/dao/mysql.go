// Package dao 负责 MySQL 连接和数据访问。
package dao

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// OpenMySQL 初始化连接池并检查部署状态。表结构由 sql/init.sql 管理。
func OpenMySQL(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	var count int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = DATABASE() AND table_name IN ('users','user_profiles','interview_records','sessions')`).Scan(&count)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("检查 MySQL 表结构: %w", err)
	}
	if count != 4 {
		_ = db.Close()
		return nil, fmt.Errorf("MySQL 表不完整，请在目标数据库执行 sql/init.sql")
	}
	return db, nil
}
