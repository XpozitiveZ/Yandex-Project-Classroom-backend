package service

import (
	"Classroom/Auth/internal/domain"
	"Classroom/Auth/internal/dto"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type UserRepo interface {
	Create(ctx context.Context, dto dto.CreateUserDTO) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	GetByID(ctx context.Context, id string) (domain.User, error)
	Update(ctx context.Context, dto dto.UpdateUserDTO) (domain.User, error)
}

type TokenRepo interface {
	Create(ctx context.Context, userID string, ttl time.Duration) (string, error)
	GetInfoByToken(ctx context.Context, token string) (domain.RefreshToken, error)
	Revoke(ctx context.Context, token string) (bool, error)
}

type Config struct {
	JwtSecret  string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type authService struct {
	logger *slog.Logger
	users  UserRepo
	tokens TokenRepo
	conf   Config
}

func NewAuthService(logger *slog.Logger, users UserRepo, tokens TokenRepo, conf Config) *authService {
	return &authService{
		logger: logger.With(slog.String("service", "auth")),
		users:  users,
		tokens: tokens,
		conf:   conf,
	}
}

func (a *authService) Register(ctx context.Context, payload dto.RegisterDTO) (string, error) {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(payload.Password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}

	user, err := a.users.Create(ctx, dto.CreateUserDTO{
		Email:        payload.Email,
		PasswordHash: passwordHash,
		FirstName:    payload.FirstName,
		LastName:     payload.LastName,
	})
	if err != nil {
		return "", fmt.Errorf("failed to create user: %w", err)
	}

	a.logger.Info("user registered", "id", user.ID)
	return user.ID, nil
}

func (a *authService) Login(ctx context.Context, payload dto.LoginDTO) (dto.TokensDTO, error) {
	user, err := a.users.GetByEmail(ctx, payload.Email)
	if errors.Is(err, domain.ErrUserNotFound) {
		return dto.TokensDTO{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return dto.TokensDTO{}, fmt.Errorf("failed to get user by email: %w", err)
	}

	if bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(payload.Password)) != nil {
		return dto.TokensDTO{}, domain.ErrInvalidCredentials
	}

	refreshToken, err := a.tokens.Create(ctx, user.ID, a.conf.RefreshTTL)
	if err != nil {
		return dto.TokensDTO{}, fmt.Errorf("failed to create refresh token: %w", err)
	}

	accessToken, err := SignJWT(user.ID, user.Role, []byte(a.conf.JwtSecret), a.conf.AccessTTL)
	if err != nil {
		return dto.TokensDTO{}, fmt.Errorf("failed to sign access token: %w", err)
	}

	a.logger.Info("user logged in", "id", user.ID)
	return dto.TokensDTO{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int32(a.conf.AccessTTL.Seconds()),
		UserID:       user.ID,
		Email:        user.Email,
		FirstName:    user.FirstName,
		LastName:     user.LastName,
		IsSuperUser:  user.IsSuperUser,
		Role:         user.Role,
	}, nil
}

func (a *authService) Refresh(ctx context.Context, refreshToken string) (string, error) {
	info, err := a.tokens.GetInfoByToken(ctx, refreshToken)
	if errors.Is(err, domain.ErrInvalidToken) {
		return "", domain.ErrInvalidToken
	}
	if err != nil {
		return "", fmt.Errorf("failed to get refresh token info: %w", err)
	}

	if info.ExpiresAt.Before(time.Now()) {
		return "", domain.ErrInvalidToken
	}

	user, err := a.users.GetByID(ctx, info.UserID)
	if err != nil {
		return "", fmt.Errorf("failed to get user by id: %w", err)
	}

	accessToken, err := SignJWT(user.ID, user.Role, []byte(a.conf.JwtSecret), a.conf.AccessTTL)
	if err != nil {
		return "", fmt.Errorf("failed to sign access token: %w", err)
	}
	return accessToken, nil
}

func (a *authService) Logout(ctx context.Context, refreshToken string) error {
	revoked, err := a.tokens.Revoke(ctx, refreshToken)
	if err != nil {
		return fmt.Errorf("failed to revoke refresh token: %w", err)
	}
	if revoked {
		a.logger.Info("user logged out")
	}
	return nil
}

func (a *authService) GetUserInfo(ctx context.Context, userID string) (domain.User, error) {
	return a.users.GetByID(ctx, userID)
}

func (a *authService) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return a.users.GetByEmail(ctx, email)
}

func (a *authService) UpdateUser(ctx context.Context, payload dto.UpdateUserDTO) (domain.User, error) {
	user, err := a.users.Update(ctx, payload)
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}
