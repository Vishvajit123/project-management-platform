package service

import (
	"context"
	"errors"
	"time"

	"project-management-platform/internal/domain/entity"
	domainrepo "project-management-platform/internal/domain/repository"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	repo      domainrepo.Repository
	jwtSecret []byte
}

func NewAuth(repo domainrepo.Repository, jwtSecret string) *AuthService {
	return &AuthService{repo: repo, jwtSecret: []byte(jwtSecret)}
}

func (a *AuthService) Register(ctx context.Context, email, displayName, password string) (*entity.User, string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	u, err := a.repo.CreateUser(ctx, email, displayName, string(hash))
	if err != nil {
		return nil, "", err
	}
	tok, err := a.signToken(u.ID)
	if err != nil {
		return nil, "", err
	}
	u.PasswordHash = ""
	return u, tok, nil
}

func (a *AuthService) Login(ctx context.Context, email, password string) (*entity.User, string, error) {
	u, err := a.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, "", err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, "", errors.New("invalid credentials")
	}
	tok, err := a.signToken(u.ID)
	if err != nil {
		return nil, "", err
	}
	u.PasswordHash = ""
	return u, tok, nil
}

func (a *AuthService) Verify(tokenString string) (string, error) {
	tok, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return a.jwtSecret, nil
	})
	if err != nil || !tok.Valid {
		return "", errors.New("invalid token")
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return "", errors.New("invalid token claims")
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return "", errors.New("missing sub")
	}
	return sub, nil
}

func (a *AuthService) signToken(userID string) (string, error) {
	claims := jwt.MapClaims{
		"sub": userID,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(7 * 24 * time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(a.jwtSecret)
}
