package controller

import (
	"Classroom/Gateway/internal/auth"
	"Classroom/Gateway/pkg/logger"
	"log/slog"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RegisterHandler регистрирует нового пользователя
// @Summary Регистрация пользователя
// @Description Создает новую учетную запись пользователя
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body auth.RegisterRequest true "Данные регистрации"
// @Success 201 {object} auth.RegisterResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 409 {object} ErrorResponse "Пользователь уже существует"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/register [post]
func (s *Server) RegisterHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.RegisterRequest](r.Context())

	resp, err := s.Auth.Register(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.Register error", slog.Any("error", err))

		if e, ok := status.FromError(err); ok {
			switch e.Code() {
			case codes.InvalidArgument:
				BadRequest(w, e.Message())
			case codes.AlreadyExists:
				AlreadyExists(w, "email already exists")
			case codes.Unavailable:
				ServiceUnavailable(w)
			}
		} else {
			InternalError(w)
		}
		return
	}

	WriteJSON(w, resp, http.StatusCreated)
}

// LoginHandler аутентифицирует пользователя
// @Summary Вход в систему
// @Description Возвращает токены доступа и обновления
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body auth.LoginRequest true "Учетные данные"
// @Success 200 {object} auth.LoginResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Неверные учетные данные"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/login [post]
func (s *Server) LoginHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.LoginRequest](r.Context())

	resp, err := s.Auth.Login(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.Login error", slog.Any("error", err))

		if e, ok := status.FromError(err); ok {
			switch e.Code() {
			case codes.InvalidArgument:
				BadRequest(w, e.Message())
			case codes.Unauthenticated:
				Unauthorized(w, "invalid credentials")
			case codes.Unavailable:
				ServiceUnavailable(w)
			}
		} else {
			InternalError(w)
		}
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// RefreshHandler обновляет токен доступа
// @Summary Обновление токена
// @Description Генерирует новую пару токенов по refresh-токену
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body auth.RefreshRequest true "Refresh токен"
// @Success 200 {object} auth.RefreshResponse
// @Failure 401 {object} ErrorResponse "Неверный refresh-токен"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/refresh [post]
func (s *Server) RefreshHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.RefreshRequest](r.Context())

	resp, err := s.Auth.Refresh(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.Refresh error", slog.Any("error", err))

		if e, ok := status.FromError(err); ok {
			switch e.Code() {
			case codes.Unauthenticated:
				Unauthorized(w, "invalid refresh token")
			case codes.Unavailable:
				ServiceUnavailable(w)
			}
		} else {
			InternalError(w)
		}
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// LogoutHandler выходит из системы
// @Summary Выход из системы
// @Description Инвалидирует токены пользователя
// @Tags Auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body auth.LogoutRequest true "Refresh-токен для отзыва"
// @Success 200 {object} auth.LogoutResponse
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/logout [post]
func (s *Server) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.LogoutRequest](r.Context())

	resp, err := s.Auth.Logout(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.Logout error", slog.Any("error", err))

		if e, ok := status.FromError(err); ok {
			switch e.Code() {
			case codes.Unavailable:
				ServiceUnavailable(w)
			}
		} else {
			InternalError(w)
		}
		return
	}
	WriteJSON(w, resp, http.StatusOK)
}

// GetUserInfoHandler возвращает информацию о пользователе
// @Summary Информация о пользователе
// @Description Возвращает данные пользователя
// @Tags Auth
// @Produce json
// @Security BearerAuth
// @Param user_id query string true "ID пользователя" example(44e7f029-82cc-46f5-83e8-34b7d056ce32)
// @Success 200 {object} auth.GetUserInfoResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 404 {object} ErrorResponse "Пользователь не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/user-info [get]
func (s *Server) GetUserInfoHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.GetUserInfoRequest](r.Context())

	resp, err := s.Auth.GetUserInfo(r.Context(), s.Redis, body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.GetUserInfo error", slog.Any("error", err))

		if e, ok := status.FromError(err); ok {
			switch e.Code() {
			case codes.InvalidArgument:
				BadRequest(w, e.Message())
			case codes.Unauthenticated:
				Unauthorized(w)
			case codes.NotFound:
				NotFound(w)
			case codes.Unavailable:
				ServiceUnavailable(w)
			}
		} else {
			InternalError(w)
		}
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}
