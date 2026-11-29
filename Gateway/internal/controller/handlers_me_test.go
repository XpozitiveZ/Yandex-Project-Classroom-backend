package controller_test

import (
	"Classroom/Gateway/internal/auth"
	"Classroom/Gateway/internal/controller"
	pb "Classroom/Gateway/pkg/api/auth"
	"Classroom/Gateway/pkg/config"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeAuthClient struct {
	pb.AuthServiceClient
	update func(*pb.UpdateUserRequest) (*pb.GetUserInfoResponse, error)
}

func (f fakeAuthClient) UpdateUser(_ context.Context, in *pb.UpdateUserRequest, _ ...grpc.CallOption) (*pb.GetUserInfoResponse, error) {
	return f.update(in)
}

func newMeServer(t *testing.T, f fakeAuthClient) (*httptest.Server, string) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Common.AuthJWTSecret = "secret"

	s := &controller.Server{
		Config: cfg,
		Redis:  redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: time.Millisecond}),
		Auth:   &auth.AuthServiceClient{Client: f, DefaultTimeout: time.Second},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /api/auth/me", s.IsAuthenticated(
		controller.StrictJSONHandlerWrapper[auth.UpdateMeRequest](s.UpdateMeHandler)))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, controller.AuthClaims{UserID: "u-1"}).SignedString([]byte("secret"))
	require.NoError(t, err)
	return srv, tok
}

func patchMe(t *testing.T, srv *httptest.Server, token, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, srv.URL+"/api/auth/me", strings.NewReader(body))
	require.NoError(t, err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestUpdateMeHandler(t *testing.T) {
	t.Run("success uses user id from the token", func(t *testing.T) {
		var got *pb.UpdateUserRequest
		srv, tok := newMeServer(t, fakeAuthClient{update: func(in *pb.UpdateUserRequest) (*pb.GetUserInfoResponse, error) {
			got = in
			return &pb.GetUserInfoResponse{UserId: "u-1", FirstName: "Иван", Role: "user"}, nil
		}})

		resp := patchMe(t, srv, tok, `{"first_name":"Иван"}`)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotNil(t, got)
		assert.Equal(t, "u-1", got.UserId)
		assert.Equal(t, "Иван", got.GetFirstName())
		assert.Nil(t, got.LastName)
	})

	t.Run("empty name from Auth is 400", func(t *testing.T) {
		srv, tok := newMeServer(t, fakeAuthClient{update: func(*pb.UpdateUserRequest) (*pb.GetUserInfoResponse, error) {
			return nil, status.Error(codes.InvalidArgument, "invalid request")
		}})
		assert.Equal(t, http.StatusBadRequest, patchMe(t, srv, tok, `{"first_name":""}`).StatusCode)
	})

	t.Run("forbidden fields are rejected with 400", func(t *testing.T) {
		srv, tok := newMeServer(t, fakeAuthClient{update: func(*pb.UpdateUserRequest) (*pb.GetUserInfoResponse, error) {
			t.Fatal("must not reach Auth")
			return nil, nil
		}})
		for _, body := range []string{`{"email":"a@b.c"}`, `{"role":"admin"}`, `{"is_superuser":true}`} {
			assert.Equal(t, http.StatusBadRequest, patchMe(t, srv, tok, body).StatusCode, body)
		}
	})

	t.Run("no token is 401", func(t *testing.T) {
		srv, _ := newMeServer(t, fakeAuthClient{})
		assert.Equal(t, http.StatusUnauthorized, patchMe(t, srv, "", `{"first_name":"a"}`).StatusCode)
	})

	t.Run("unknown user is 404", func(t *testing.T) {
		srv, tok := newMeServer(t, fakeAuthClient{update: func(*pb.UpdateUserRequest) (*pb.GetUserInfoResponse, error) {
			return nil, status.Error(codes.NotFound, "user not found")
		}})
		assert.Equal(t, http.StatusNotFound, patchMe(t, srv, tok, `{"first_name":"a"}`).StatusCode)
	})
}
