package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"interview-agent/internal/storage/mysql"
)

var (
	ErrUserExists        = errors.New("用户名已存在")
	ErrInvalidCredential = errors.New("用户名或密码错误")
	ErrUsernameLength    = errors.New("参数不合法: 用户名长度需在 2-32 字符之间")
	ErrPasswordLength    = errors.New("参数不合法: 密码长度需在 6-64 字符之间")
)

// Service 认证服务
type Service struct {
	users     *mysql.UserDAO
	jwtSecret []byte
}

// NewService 创建认证服务，自动建表
func NewService(db *sql.DB, jwtSecret string) (*Service, error) {
	s := &Service{
		users:     mysql.NewUserDAO(db),
		jwtSecret: []byte(jwtSecret),
	}
	if err := s.users.Migrate(context.Background()); err != nil {
		return nil, err
	}
	slog.Info("用户表就绪", "component", "auth")
	return s, nil
}

// Register 注册新用户，返回 JWT
func (s *Service) Register(ctx context.Context, username, password string) (string, error) {
	if err := validateInput(username, password); err != nil {
		return "", err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	if err := s.users.Create(ctx, username, string(hash)); err != nil {
		if errors.Is(err, mysql.ErrDuplicateUser) {
			return "", ErrUserExists
		}
		return "", err
	}

	return s.generateToken(username)
}

// Login 登录验证，返回 JWT
func (s *Service) Login(ctx context.Context, username, password string) (string, error) {
	hash, err := s.users.GetPasswordHash(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidCredential
	}
	if err != nil {
		return "", err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return "", ErrInvalidCredential
	}

	return s.generateToken(username)
}

// ValidateToken 验证 JWT，返回 username
func (s *Service) ValidateToken(tokenStr string) (string, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New(fmt.Sprintf("unexpected signing method: %v", t.Header["alg"]))
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return "", err
	}

	sub, err := token.Claims.GetSubject()
	if err != nil || sub == "" {
		return "", errors.New("auth: missing subject in token")
	}

	return sub, nil
}

func (s *Service) generateToken(username string) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   username,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}

func validateInput(username, password string) error {
	uLen := utf8.RuneCountInString(username)
	if uLen < 2 || uLen > 32 {
		return ErrUsernameLength
	}
	pLen := utf8.RuneCountInString(password)
	if pLen < 6 || pLen > 64 {
		return ErrPasswordLength
	}
	return nil
}
