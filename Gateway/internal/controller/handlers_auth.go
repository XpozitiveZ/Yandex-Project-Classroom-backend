package controller

import (
	"Classroom/Gateway/internal/auth"
	"Classroom/Gateway/pkg/logger"
	"log/slog"
	"net/http"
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
		handleGRPCError(w, err)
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
		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// RefreshHandler обновляет токен доступа
// @Summary Обновление токена
// @Description Возвращает новый access-токен по действующему refresh-токену. Refresh-токен остаётся действительным до истечения срока или отзыва.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body auth.RefreshRequest true "Refresh токен"
// @Success 200 {object} auth.RefreshResponse
// @Failure 400 {object} ErrorResponse "Некорректное тело запроса"
// @Failure 401 {object} ErrorResponse "Недействительный или просроченный refresh-токен"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/refresh [post]
func (s *Server) RefreshHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.RefreshRequest](r.Context())

	resp, err := s.Auth.Refresh(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.Refresh error", slog.Any("error", err))
		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// LogoutHandler выходит из системы
// @Summary Выход из системы
// @Description Отзывает переданный refresh-токен. Уже выданный access-токен действует до истечения срока. При успешном выходе возвращает пустой JSON-объект.
// @Tags Auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body auth.LogoutRequest true "Refresh-токен для отзыва"
// @Success 200 {object} auth.LogoutResponse
// @Failure 400 {object} ErrorResponse "Некорректное тело запроса"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/logout [post]
func (s *Server) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.LogoutRequest](r.Context())

	resp, err := s.Auth.Logout(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.Logout error", slog.Any("error", err))
		handleGRPCError(w, err)
		return
	}
	WriteJSON(w, resp, http.StatusOK)
}

// GetUserInfoHandler возвращает информацию о пользователе
// @Summary Информация о пользователе
// @Description Возвращает профиль по ID. Чужой профиль доступен при наличии общего курса, а также администраторам и суперпользователям.
// @Tags Auth
// @Produce json
// @Security BearerAuth
// @Param user_id query string true "UUID пользователя" format(uuid) extensions(x-example=44e7f029-82cc-46f5-83e8-34b7d056ce32)
// @Success 200 {object} auth.GetUserInfoResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Нет доступа к профилю пользователя"
// @Failure 404 {object} ErrorResponse "Пользователь не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/user-info [get]
func (s *Server) GetUserInfoHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[auth.GetUserInfoRequest](r.Context())

	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	if body.UserID != claims.UserID && !claims.IsSuperUser && claims.Role != "admin" {
		shared, err := s.Courses.HaveSharedCourse(r.Context(), claims.UserID, body.UserID)
		if err != nil {
			logger.Error(r.Context(), "Handler courses.HaveSharedCourse error", slog.Any("error", err))
			handleGRPCError(w, err)
			return
		}
		if !shared {
			Forbidden(w)
			return
		}
	}

	resp, err := s.Auth.GetUserInfo(r.Context(), s.Redis, body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.GetUserInfo error", slog.Any("error", err))
		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// MeHandler возвращает информацию текущего пользователя
// @Summary Информация текущего пользователя
// @Description Возвращает актуальный профиль пользователя по ID из access-токена.
// @Tags Auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} auth.GetUserInfoResponse
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 404 {object} ErrorResponse "Пользователь не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/me [get]
func (s *Server) MeHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}

	body := auth.GetUserInfoRequest{
		UserID: claims.UserID,
	}

	resp, err := s.Auth.GetUserInfo(r.Context(), s.Redis, body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.GetUserInfo error", slog.Any("error", err))
		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// UpdateMeHandler обновляет профиль текущего пользователя
// @Summary Редактирование профиля
// @Description Обновляет имя или фамилию текущего пользователя. Передайте хотя бы одно из полей first_name и last_name. Пробелы по краям удаляются, после чего длина каждого переданного значения должна составлять от 1 до 100 символов. Неизвестные поля отклоняются с кодом 400.
// @Tags Auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body auth.UpdateMeRequest true "Поля профиля"
// @Success 200 {object} auth.GetUserInfoResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 404 {object} ErrorResponse "Пользователь не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /auth/me [patch]
func (s *Server) UpdateMeHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	body := GetBody[auth.UpdateMeRequest](r.Context())

	resp, err := s.Auth.UpdateUser(r.Context(), s.Redis, claims.UserID, body)
	if err != nil {
		logger.Error(r.Context(), "Handler auth.UpdateUser error", slog.Any("error", err))
		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}
