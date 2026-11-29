package controller_test

import (
	"Classroom/Auth/internal/controller"
	mocks "Classroom/Auth/internal/controller/mocks"
	"Classroom/Auth/internal/domain"
	"Classroom/Auth/internal/dto"
	pb "Classroom/Auth/pkg/api/auth"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestAuthController_Register(t *testing.T) {
	type MockBehavior func(svc *mocks.MockAuthService, req *pb.RegisterRequest)

	testCases := []struct {
		name         string
		mockBehavior MockBehavior
		req          *pb.RegisterRequest
		want         *pb.RegisterResponse
		wantErr      error
	}{
		{
			name: "success",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.RegisterRequest) {
				svc.EXPECT().Register(mock.Anything, dto.RegisterDTO{
					Email:     req.Email,
					Password:  req.Password,
					FirstName: req.FirstName,
					LastName:  req.LastName,
				}).Return("123", nil)
			},
			req: &pb.RegisterRequest{
				Email:     "email@email.com",
				Password:  "password",
				FirstName: "name",
				LastName:  "last",
			},
			want: &pb.RegisterResponse{UserId: "123"},
		},
		{
			name:         "invalid email",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.RegisterRequest) {},
			req: &pb.RegisterRequest{
				Email:     "email@e",
				Password:  "password",
				FirstName: "name",
				LastName:  "last",
			},
			wantErr: status.Error(codes.InvalidArgument, "invalid request: Key: 'RegisterDTO.Email' Error:Field validation for 'Email' failed on the 'email' tag"),
		},
		{
			name: "user already exists",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.RegisterRequest) {
				svc.EXPECT().Register(mock.Anything, dto.RegisterDTO{
					Email:     req.Email,
					Password:  req.Password,
					FirstName: req.FirstName,
					LastName:  req.LastName,
				}).Return("", domain.ErrUserAlreadyExists)
			},
			req: &pb.RegisterRequest{
				Email:     "email@email.com",
				Password:  "password",
				FirstName: "name",
				LastName:  "last",
			},
			wantErr: status.Error(codes.AlreadyExists, "user already exists"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockAuthService(t)
			tc.mockBehavior(svc, tc.req)
			c := controller.NewAuthController(slog.Default(), svc)
			got, err := c.Register(context.Background(), tc.req)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthController_Login(t *testing.T) {
	type MockBehavior func(svc *mocks.MockAuthService, req *pb.LoginRequest)

	testCases := []struct {
		name         string
		mockBehavior MockBehavior
		req          *pb.LoginRequest
		want         *pb.LoginResponse
		wantErr      error
	}{
		{
			name: "success",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.LoginRequest) {
				svc.EXPECT().Login(mock.Anything, dto.LoginDTO{
					Email:    req.Email,
					Password: req.Password,
				}).Return(dto.TokensDTO{
					AccessToken:  "token",
					RefreshToken: "token2",
					ExpiresIn:    3600,
					UserID:       "user-id",
					Email:        "email@email.com",
					FirstName:    "John",
					LastName:     "Doe",
					IsSuperUser:  false,
				}, nil)
			},
			req: &pb.LoginRequest{
				Email:    "email@email.com",
				Password: "password",
			},
			want: &pb.LoginResponse{
				AccessToken:  "token",
				RefreshToken: "token2",
				ExpiresIn:    3600,
				User: &pb.User{
					UserId:      "user-id",
					Email:       "email@email.com",
					FirstName:   "John",
					LastName:    "Doe",
					IsSuperuser: false,
				},
			},
		},
		{
			name:         "invalid email",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.LoginRequest) {},
			req: &pb.LoginRequest{
				Email:    "email@e",
				Password: "password",
			},
			wantErr: status.Error(codes.InvalidArgument, "invalid request: Key: 'LoginDTO.Email' Error:Field validation for 'Email' failed on the 'email' tag"),
		},
		{
			name: "invalid credentials",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.LoginRequest) {
				svc.EXPECT().Login(mock.Anything, dto.LoginDTO{
					Email:    req.Email,
					Password: req.Password,
				}).Return(dto.TokensDTO{}, domain.ErrInvalidCredentials)
			},
			req: &pb.LoginRequest{
				Email:    "email@email.com",
				Password: "password",
			},
			wantErr: status.Error(codes.Unauthenticated, "invalid credentials"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockAuthService(t)
			tc.mockBehavior(svc, tc.req)
			c := controller.NewAuthController(slog.Default(), svc)
			got, err := c.Login(context.Background(), tc.req)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthController_Refresh(t *testing.T) {
	type MockBehavior func(svc *mocks.MockAuthService, req *pb.RefreshRequest)

	testCases := []struct {
		name         string
		mockBehavior MockBehavior
		req          *pb.RefreshRequest
		want         *pb.RefreshResponse
		wantErr      error
	}{
		{
			name: "success",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.RefreshRequest) {
				svc.EXPECT().Refresh(mock.Anything, req.RefreshToken).Return("token", nil)
			},
			req: &pb.RefreshRequest{
				RefreshToken: "token",
			},
			want: &pb.RefreshResponse{
				AccessToken: "token",
			},
		},
		{
			name: "invalid token",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.RefreshRequest) {
				svc.EXPECT().Refresh(mock.Anything, req.RefreshToken).Return("", domain.ErrInvalidToken)
			},
			req: &pb.RefreshRequest{
				RefreshToken: "token",
			},
			wantErr: status.Error(codes.Unauthenticated, "invalid token"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockAuthService(t)
			tc.mockBehavior(svc, tc.req)
			c := controller.NewAuthController(slog.Default(), svc)
			got, err := c.Refresh(context.Background(), tc.req)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthController_Logout(t *testing.T) {
	type MockBehavior func(svc *mocks.MockAuthService, req *pb.LogoutRequest)

	testCases := []struct {
		name         string
		mockBehavior MockBehavior
		req          *pb.LogoutRequest
		want         *pb.LogoutResponse
		wantErr      error
	}{
		{
			name: "success",
			mockBehavior: func(svc *mocks.MockAuthService, req *pb.LogoutRequest) {
				svc.EXPECT().Logout(mock.Anything, req.RefreshToken).Return(nil)
			},
			req: &pb.LogoutRequest{
				RefreshToken: "token",
			},
			want: &pb.LogoutResponse{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockAuthService(t)
			tc.mockBehavior(svc, tc.req)
			c := controller.NewAuthController(slog.Default(), svc)
			got, err := c.Logout(context.Background(), tc.req)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthController_UpdateUser(t *testing.T) {
	id := "d277084b-e1f6-4670-825b-53951d20b5d3"
	str := func(s string) *string { return &s }

	t.Run("success trims and returns user", func(t *testing.T) {
		svc := mocks.NewMockAuthService(t)
		svc.EXPECT().UpdateUser(mock.Anything, dto.UpdateUserDTO{ID: id, FirstName: str("Иван")}).
			Return(domain.User{ID: id, FirstName: "Иван", LastName: "Иванов", Role: "user"}, nil)

		got, err := controller.NewAuthController(slog.Default(), svc).
			UpdateUser(context.Background(), &pb.UpdateUserRequest{UserId: id, FirstName: str("  Иван ")})
		require.NoError(t, err)
		assert.Equal(t, "Иван", got.FirstName)
		assert.Equal(t, "user", got.Role)
	})

	invalid := map[string]*pb.UpdateUserRequest{
		"empty first name": {UserId: id, FirstName: str("   ")},
		"too long name":    {UserId: id, LastName: str(strings.Repeat("a", 101))},
		"nothing to set":   {UserId: id},
		"bad id":           {UserId: "x", FirstName: str("a")},
	}
	for name, req := range invalid {
		t.Run(name, func(t *testing.T) {
			_, err := controller.NewAuthController(slog.Default(), mocks.NewMockAuthService(t)).
				UpdateUser(context.Background(), req)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}

	t.Run("unknown user is not found", func(t *testing.T) {
		svc := mocks.NewMockAuthService(t)
		svc.EXPECT().UpdateUser(mock.Anything, mock.Anything).Return(domain.User{}, domain.ErrUserNotFound)

		_, err := controller.NewAuthController(slog.Default(), svc).
			UpdateUser(context.Background(), &pb.UpdateUserRequest{UserId: id, FirstName: str("a")})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})
}
