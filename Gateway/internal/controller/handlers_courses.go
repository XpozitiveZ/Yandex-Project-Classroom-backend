package controller

import (
	"Classroom/Gateway/internal/courses"
	"Classroom/Gateway/internal/redis"
	"Classroom/Gateway/pkg/logger"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CreateCourseHandler создает новый курс
// @Summary Создание курса
// @Description Создает новый курс
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.CreateCourseRequest true "Данные для создания курса"
// @Success 201 {object} courses.CreateCourseResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/create [post]
func (s *Server) CreateCourseHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.CreateCourseRequest](r.Context())
	claims, _ := GetClaims(r.Context())
	body.UserID = claims.UserID

	resp, err := s.Courses.CreateCourse(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.CreateCourse error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	err = redis.Put(s.Redis, r.Context(), "Courses.IsTeacher", fmt.Sprintf("%s:%s", resp.Course.TeacherID, resp.Course.CourseID), courses.IsTeacherResponse{IsTeacher: true}, 24*time.Hour)
	logger.Debug(r.Context(), "Courses.IsTeacher cached", slog.Any("error", err))

	WriteJSON(w, resp, http.StatusCreated)
}

// GetCourseHandler возвращает информацию о курсе
// @Summary Получение курса
// @Description Участник курса получает полные данные. Остальные пользователи получают краткую карточку видимого публичного курса.
// @Tags Courses
// @Produce json
// @Security BearerAuth
// @Param course_id query string true "UUID курса" format(uuid) extensions(x-example=44e7f029-82cc-46f5-83e8-34b7d056ce32)
// @Success 200 {object} courses.GetCourseResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Курс не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course [get]
func (s *Server) GetCourseHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.GetCourseRequest](r.Context())
	claims, _ := GetClaims(r.Context())
	body.UserID = claims.UserID
	logger.Debug(r.Context(), "debug", slog.Any("user_id", body.UserID))

	isMember, err := s.IsMember(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsMember error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	resp, err := s.Courses.GetCourse(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.GetCourse error", slog.Any("error", err))

		if !isMember && status.Code(err) == codes.NotFound {
			Forbidden(w)
			return
		}
		handleGRPCError(w, err)
		return
	}

	if !isMember {
		if !resp.Course.Public || !resp.Course.Visibility {
			Forbidden(w)
			return
		}
		resp.Course = courses.BriefCourse(resp.Course)
	}

	WriteJSON(w, resp, http.StatusOK)
}

// GetCoursesHandler возвращает список курсов
// @Summary Получение списка курсов
// @Description Возвращает все курсы, где текущий пользователь учитель или студент
// @Tags Courses
// @Produce json
// @Security BearerAuth
// @Success 200 {object} courses.GetCoursesResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/courses [get]
func (s *Server) GetCoursesHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.GetCoursesRequest](r.Context())
	claims, _ := GetClaims(r.Context())
	body.UserID = claims.UserID

	resp, err := s.Courses.GetCourses(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.GetCourses error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// GetCoursesByStudentHandler возвращает курсы студента
// @Summary Получение курсов студента
// @Description Возвращает курсы, на которые записан текущий пользователь
// @Tags Courses
// @Produce json
// @Security BearerAuth
// @Success 200 {object} courses.GetCoursesResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/student-courses [get]
func (s *Server) GetCoursesByStudentHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.GetCoursesByStudentRequest](r.Context())
	claims, _ := GetClaims(r.Context())
	body.StudentId = claims.UserID

	resp, err := s.Courses.GetCoursesByStudent(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "handler courses.GetCoursesByStudent error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// GetCoursesByTeacherHandler возвращает курсы преподавателя
// @Summary Получение курсов преподавателя
// @Description Возвращает курсы, которые ведёт текущий пользователь
// @Tags Courses
// @Produce json
// @Security BearerAuth
// @Success 200 {object} courses.GetCoursesResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/teacher-courses [get]
func (s *Server) GetCoursesByTeacherHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.GetCoursesByTeacherRequest](r.Context())
	claims, _ := GetClaims(r.Context())
	body.TeacherID = claims.UserID

	resp, err := s.Courses.GetCoursesByTeacher(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.GetCoursesByTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// UpdateCourseHandler обновляет информацию о курсе
// @Summary Обновление курса
// @Description Обновляет информацию о курсе
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.UpdateCourseRequest true "Данные для обновления"
// @Success 200 {object} courses.UpdateCourseResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Курс не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/update [put]
func (s *Server) UpdateCourseHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.UpdateCourseRequest](r.Context())

	isTeacher, err := s.IsTeacher(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	if !isTeacher {
		Forbidden(w)
		return
	}

	resp, err := s.Courses.UpdateCourse(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.UpdateCourse error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	if body.Visibility != nil {
		s.invalidateMemberCache(r.Context(), body.CourseID)
	}

	WriteJSON(w, resp, http.StatusOK)
}

// DeleteCourseHandler удаляет курс
// @Summary Удаление курса
// @Description Удаляет курс по идентификатору
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.DeleteCourseRequest true "Идентификатор курса"
// @Success 200 {object} courses.DeleteCourseResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Курс не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/delete [delete]
func (s *Server) DeleteCourseHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.DeleteCourseRequest](r.Context())

	isTeacher, err := s.IsTeacher(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	if !isTeacher {
		Forbidden(w)
		return
	}

	resp, err := s.Courses.DeleteCourse(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.DeleteCourse error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	err = redis.Delete(s.Redis, r.Context(), "Courses.IsTeacher", fmt.Sprintf("%s:%s", resp.Course.TeacherID, resp.Course.CourseID))
	logger.Debug(r.Context(), "Courses.IsTeacher uncached", slog.Any("error", err))

	WriteJSON(w, resp, http.StatusOK)
}

// EnrollUserHandler записывает пользователя на курс
// @Summary Запись на курс
// @Description Преподаватель курса записывает студента по user_id или email. Если переданы оба поля, используется user_id.
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.EnrollUserRequest true "Данные для записи"
// @Success 200 {object} courses.EnrollUserResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Курс или пользователь не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/enroll [post]
func (s *Server) EnrollUserHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.EnrollUserRequest](r.Context())

	isTeacher, err := s.IsTeacher(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	if !isTeacher {
		Forbidden(w)
		return
	}

	if body.UserID == "" {
		if body.Email == "" {
			BadRequest(w, "user_id or email is required")
			return
		}
		user, err := s.Auth.GetUserByEmail(r.Context(), body.Email)
		if err != nil {
			logger.Error(r.Context(), "Handler auth.GetUserByEmail error", slog.Any("error", err))

			handleGRPCError(w, err)
			return
		}
		body.UserID = user.UserID
	}

	resp, err := s.Courses.EnrollUser(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.EnrollUser error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	err = redis.Put(s.Redis, r.Context(), "Courses.IsMember", fmt.Sprintf("%s:%s", body.UserID, body.CourseID), courses.IsMemberResponse{IsMember: true}, 24*time.Hour)
	logger.Debug(r.Context(), "Courses.IsMember cached", slog.Any("error", err))

	WriteJSON(w, resp, http.StatusOK)
}

// ExpelUserHandler отчисляет пользователя с курса
// @Summary Отчисление с курса
// @Description Отчисляет пользователя с указанного курса
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.ExpelUserRequest true "Данные для отчисления"
// @Success 200 {object} courses.ExpelUserResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Курс или пользователь не найден"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/expel [post]
func (s *Server) ExpelUserHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.ExpelUserRequest](r.Context())

	isTeacher, err := s.IsTeacher(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	if !isTeacher {
		Forbidden(w)
		return
	}

	resp, err := s.Courses.ExpelUser(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.EnrollUser error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	err = redis.Delete(s.Redis, r.Context(), "Courses.IsMember", fmt.Sprintf("%s:%s", body.UserID, body.CourseID))
	logger.Debug(r.Context(), "Course.IsMember uncached", slog.Any("error", err))

	WriteJSON(w, resp, http.StatusOK)
}

// GetCourseStudentsHandler возвращает студентов курса
// @Summary Получение студентов курса
// @Description Возвращает список студентов, записанных на курс, с поддержкой пагинации
// @Tags Courses
// @Produce json
// @Security BearerAuth
// @Param course_id query string true "UUID курса" format(uuid) extensions(x-example=a3d8e9b0-5c1f-4e9d-8c1a-2b3c4d5e6f7a)
// @Param index query int false "Номер страницы с нуля" default(0) minimum(0)
// @Param limit query int false "Число записей на страницу. При 0 список пуст" default(0) minimum(0)
// @Success 200 {object} courses.GetCourseStudentsResponse
// @Failure 400 {object} ErrorResponse "Некорректные параметры запроса"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/students [get]
func (s *Server) GetCourseStudentsHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.GetCourseStudentsRequest](r.Context())

	isMember, err := s.IsMember(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsMember error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	if !isMember {
		Forbidden(w)
		return
	}

	resp, err := s.Courses.GetCourseStudents(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.GetCourseStudents error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// LeaveCourseHandler позволяет студенту покинуть курс
// @Summary Выход с курса
// @Description Текущий пользователь покидает курс. Преподаватель покинуть свой курс не может
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.LeaveCourseRequest true "Данные"
// @Success 200 {object} courses.LeaveCourseResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 404 {object} ErrorResponse "Запись не найдена"
// @Failure 409 {object} ErrorResponse "Преподаватель не может покинуть курс"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/leave [post]
func (s *Server) LeaveCourseHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.LeaveCourseRequest](r.Context())
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	body.UserID = claims.UserID

	resp, err := s.Courses.LeaveCourse(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.LeaveCourse error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	redis.Delete(s.Redis, r.Context(), "Courses.IsMember", fmt.Sprintf("%s:%s", claims.UserID, body.CourseID))

	WriteJSON(w, resp, http.StatusOK)
}

// CreateInviteHandler создаёт код приглашения на курс
// @Summary Создание приглашения
// @Description Создаёт код приглашения. Доступно преподавателю курса
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.CreateInviteRequest true "Данные"
// @Success 201 {object} courses.CreateInviteResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/invite [post]
func (s *Server) CreateInviteHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.CreateInviteRequest](r.Context())
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	body.UserID = claims.UserID

	isTeacher, err := s.IsTeacher(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}
	if !isTeacher {
		Forbidden(w)
		return
	}

	resp, err := s.Courses.CreateInvite(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.CreateInvite error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusCreated)
}

// RevokeInviteHandler отзывает код приглашения
// @Summary Отзыв приглашения
// @Description Удаляет код приглашения. Доступно преподавателю курса
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.RevokeInviteRequest true "Данные"
// @Success 200 {object} courses.RevokeInviteResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Приглашение не найдено"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/invite [delete]
func (s *Server) RevokeInviteHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.RevokeInviteRequest](r.Context())

	isTeacher, err := s.IsTeacher(r.Context(), body.CourseID)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.IsTeacher error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}
	if !isTeacher {
		Forbidden(w)
		return
	}

	resp, err := s.Courses.RevokeInvite(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.RevokeInvite error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// JoinByCodeHandler записывает пользователя на курс по коду приглашения
// @Summary Вступление по коду
// @Description Записывает текущего пользователя на курс по коду приглашения
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.JoinByCodeRequest true "Код приглашения"
// @Success 200 {object} courses.JoinByCodeResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 404 {object} ErrorResponse "Код не найден"
// @Failure 409 {object} ErrorResponse "Уже участник курса"
// @Failure 410 {object} ErrorResponse "Приглашение истекло"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/join [post]
func (s *Server) JoinByCodeHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.JoinByCodeRequest](r.Context())
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	body.UserID = claims.UserID

	resp, err := s.Courses.JoinByCode(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.JoinByCode error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	redis.Delete(s.Redis, r.Context(), "Courses.IsMember", fmt.Sprintf("%s:%s", claims.UserID, resp.Enrollment.CourseID))

	WriteJSON(w, resp, http.StatusOK)
}

// invalidateMemberCache сбрасывает кэш Courses.IsMember всех студентов курса
// (после смены visibility доступ студентов меняется).
func (s *Server) invalidateMemberCache(ctx context.Context, courseID string) {
	const pageSize = 100
	for index := int32(0); ; index++ {
		resp, err := s.Courses.GetCourseStudents(ctx, courses.GetCourseStudentsRequest{
			CourseID: courseID, Index: index, Limit: pageSize,
		})
		if err != nil {
			logger.Error(ctx, "failed to list students for cache invalidation", slog.Any("error", err))
			return
		}
		for _, st := range resp.Students {
			_ = redis.Delete(s.Redis, ctx, "Courses.IsMember", fmt.Sprintf("%s:%s", st.UserID, courseID))
		}
		if len(resp.Students) < pageSize {
			return
		}
	}
}

// ListPublicCoursesHandler возвращает каталог публичных курсов
// @Summary Каталог публичных курсов
// @Description Курсы с public = true и visibility = true, от новых к старым. is_member показывает, что пользователь уже участник
// @Tags Courses
// @Produce json
// @Security BearerAuth
// @Param index query int false "Номер страницы с нуля" default(0) minimum(0)
// @Param limit query int false "Размер страницы от 1 до 100. Значение 0 использует размер 20" default(20) minimum(0) maximum(100)
// @Param q query string false "Поиск по подстроке в названии"
// @Success 200 {object} courses.ListPublicCoursesResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/public [get]
func (s *Server) ListPublicCoursesHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.ListPublicCoursesRequest](r.Context())
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	body.UserID = claims.UserID
	if body.Limit == 0 {
		body.Limit = 20
	}
	if body.Limit < 1 || body.Limit > 100 || body.Index < 0 {
		BadRequest(w, "index must be >= 0 and limit between 1 and 100")
		return
	}

	resp, err := s.Courses.ListPublicCourses(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.ListPublicCourses error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	WriteJSON(w, resp, http.StatusOK)
}

// JoinPublicCourseHandler записывает пользователя в публичный курс
// @Summary Вступление в публичный курс
// @Description Доступно, если public = true и visibility = true. Иначе 404
// @Tags Courses
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body courses.JoinPublicCourseRequest true "Данные"
// @Success 200 {object} courses.JoinPublicCourseResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 404 {object} ErrorResponse "Курс не найден"
// @Failure 409 {object} ErrorResponse "Уже участник курса"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /courses/course/join-public [post]
func (s *Server) JoinPublicCourseHandler(w http.ResponseWriter, r *http.Request) {
	body := GetBody[courses.JoinPublicCourseRequest](r.Context())
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	body.UserID = claims.UserID

	resp, err := s.Courses.JoinPublicCourse(r.Context(), body)
	if err != nil {
		logger.Error(r.Context(), "Handler courses.JoinPublicCourse error", slog.Any("error", err))

		handleGRPCError(w, err)
		return
	}

	err = redis.Put(s.Redis, r.Context(), "Courses.IsMember", fmt.Sprintf("%s:%s", claims.UserID, body.CourseID), courses.IsMemberResponse{IsMember: true}, 24*time.Hour)
	logger.Debug(r.Context(), "Courses.IsMember cached", slog.Any("error", err))

	WriteJSON(w, resp, http.StatusOK)
}
