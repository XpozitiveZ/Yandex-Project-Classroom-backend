package controller

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"Classroom/Auth/internal/domain"
	"Classroom/Auth/internal/dto"
	pb "Classroom/Auth/pkg/api/auth"

	"github.com/go-playground/validator/v10"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthService interface {
	Register(ctx context.Context, dto dto.RegisterDTO) (string, error)
	Login(ctx context.Context, dto dto.LoginDTO) (dto.TokensDTO, error)
	Refresh(ctx context.Context, refreshToken string) (string, error)
	Logout(ctx context.Context, refreshToken string) error
	GetUserInfo(ctx context.Context, userID string) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	UpdateUser(ctx context.Context, payload dto.UpdateUserDTO) (domain.User, error)
}

type authController struct {
	svc      AuthService
	logger   *slog.Logger
	validate *validator.Validate
	pb.UnimplementedAuthServiceServer
}

func NewAuthController(logger *slog.Logger, svc AuthService) *authController {
	validate := validator.New()
	return &authController{
		svc:      svc,
		logger:   logger,
		validate: validate,
	}
}

func (c *authController) Init(srv *grpc.Server) {
	pb.RegisterAuthServiceServer(srv, c)
}

func (c *authController) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	const op = "controller.Register"
	logger := c.logger.With(slog.String("op", op))

	dto := dto.RegisterDTO{
		Email:     req.Email,
		Password:  req.Password,
		FirstName: req.FirstName,
		LastName:  req.LastName,
	}

	if err := c.validate.Struct(dto); err != nil {
		logger.Debug("invalid request", "err", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}

	userID, err := c.svc.Register(ctx, dto)

	if errors.Is(err, domain.ErrUserAlreadyExists) {
		logger.Debug("user already exists")
		return nil, status.Errorf(codes.AlreadyExists, "user already exists")
	}
	if err != nil {
		logger.Error("failed to register user", "err", err)
		return nil, status.Error(codes.Internal, "failed to register user")
	}

	return &pb.RegisterResponse{UserId: userID}, nil
}

func (c *authController) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	const op = "controller.Login"
	logger := c.logger.With(slog.String("op", op))

	dto := dto.LoginDTO{
		Email:    req.Email,
		Password: req.Password,
	}

	if err := c.validate.Struct(dto); err != nil {
		logger.Debug("invalid request", "err", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}

	tokens, err := c.svc.Login(ctx, dto)

	if errors.Is(err, domain.ErrInvalidCredentials) {
		logger.Debug("invalid credentials")
		return nil, status.Errorf(codes.Unauthenticated, "invalid credentials")
	}
	if err != nil {
		logger.Error("failed to login user", "err", err)
		return nil, status.Error(codes.Internal, "failed to login user")
	}

	return &pb.LoginResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresIn:    tokens.ExpiresIn,
		User: &pb.User{
			UserId:      tokens.UserID,
			Email:       tokens.Email,
			FirstName:   tokens.FirstName,
			LastName:    tokens.LastName,
			IsSuperuser: tokens.IsSuperUser,
			Role:        tokens.Role,
		},
	}, nil
}

func (c *authController) Refresh(ctx context.Context, req *pb.RefreshRequest) (*pb.RefreshResponse, error) {
	const op = "controller.Refresh"
	logger := c.logger.With(slog.String("op", op))

	accessToken, err := c.svc.Refresh(ctx, req.RefreshToken)

	if errors.Is(err, domain.ErrInvalidToken) {
		logger.Debug("invalid token")
		return nil, status.Errorf(codes.Unauthenticated, "invalid token")
	}
	if err != nil {
		logger.Error("failed to refresh token", "err", err)
		return nil, status.Error(codes.Internal, "failed to refresh token")
	}

	return &pb.RefreshResponse{AccessToken: accessToken}, nil
}

func (c *authController) Logout(ctx context.Context, req *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	const op = "controller.Logout"
	logger := c.logger.With(slog.String("op", op))

	if err := c.svc.Logout(ctx, req.RefreshToken); err != nil {
		logger.Error("failed to logout user", "err", err)
		return nil, status.Error(codes.Internal, "failed to logout user")
	}

	return &pb.LogoutResponse{}, nil
}

func (c *authController) GetUserInfo(ctx context.Context, req *pb.GetUserInfoRequest) (*pb.GetUserInfoResponse, error) {
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}
	user, err := c.svc.GetUserInfo(ctx, req.UserId)
	if errors.Is(err, domain.ErrUserNotFound) {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	if err != nil {
		c.logger.Error("failed to get user info", "err", err, "id", req.UserId)
		return nil, status.Error(codes.Internal, "failed to get user info")
	}

	return &pb.GetUserInfoResponse{
		UserId:      user.ID,
		Email:       user.Email,
		FirstName:   user.FirstName,
		LastName:    user.LastName,
		IsSuperuser: user.IsSuperUser,
		Role:        user.Role,
	}, nil
}

func (c *authController) GetUserByEmail(ctx context.Context, req *pb.GetUserByEmailRequest) (*pb.GetUserInfoResponse, error) {
	if err := c.validate.Var(req.Email, "required,email"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid email")
	}
	user, err := c.svc.GetUserByEmail(ctx, req.Email)
	if errors.Is(err, domain.ErrUserNotFound) {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	if err != nil {
		c.logger.Error("failed to get user by email", "err", err)
		return nil, status.Error(codes.Internal, "failed to get user by email")
	}

	return &pb.GetUserInfoResponse{
		UserId:      user.ID,
		Email:       user.Email,
		FirstName:   user.FirstName,
		LastName:    user.LastName,
		IsSuperuser: user.IsSuperUser,
		Role:        user.Role,
	}, nil
}

func (c *authController) UpdateUser(ctx context.Context, req *pb.UpdateUserRequest) (*pb.GetUserInfoResponse, error) {
	payload := dto.UpdateUserDTO{ID: req.UserId, FirstName: req.FirstName, LastName: req.LastName}
	if payload.FirstName != nil {
		trimmed := strings.TrimSpace(*payload.FirstName)
		payload.FirstName = &trimmed
	}
	if payload.LastName != nil {
		trimmed := strings.TrimSpace(*payload.LastName)
		payload.LastName = &trimmed
	}
	if payload.FirstName == nil && payload.LastName == nil {
		return nil, status.Error(codes.InvalidArgument, "nothing to update")
	}
	if err := c.validate.Struct(payload); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}

	user, err := c.svc.UpdateUser(ctx, payload)
	if errors.Is(err, domain.ErrUserNotFound) {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	if err != nil {
		c.logger.Error("failed to update user", "err", err, "id", req.UserId)
		return nil, status.Error(codes.Internal, "failed to update user")
	}

	return &pb.GetUserInfoResponse{
		UserId:      user.ID,
		Email:       user.Email,
		FirstName:   user.FirstName,
		LastName:    user.LastName,
		IsSuperuser: user.IsSuperUser,
		Role:        user.Role,
	}, nil
}
