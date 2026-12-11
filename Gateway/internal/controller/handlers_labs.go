package controller

import (
	"context"
	"log/slog"
	"net/http"

	"Classroom/Gateway/internal/tasks"
	pb "Classroom/Gateway/pkg/api/tasks"
	"Classroom/Gateway/pkg/logger"
)

type labAccess int

const (
	labMember labAccess = iota
	labTeacher
	labStudent
)

// authorizeLab returns true for the teacher view only when the caller owns the course.
func (s *Server) authorizeLab(w http.ResponseWriter, r *http.Request, taskID string, access labAccess) (teacher, allowed bool) {
	ctx := r.Context()
	task, err := s.Tasks.GetTask(ctx, tasks.GetTaskRequest{TaskID: taskID})
	if err != nil {
		handleGRPCError(w, err)
		return false, false
	}
	if access != labStudent {
		teacher, err = s.IsTeacher(ctx, task.Task.CourseID)
		if err != nil {
			handleGRPCError(w, err)
			return false, false
		}
		if teacher {
			return true, true
		}
	}
	if access != labTeacher {
		member, err := s.IsStudent(ctx, task.Task.CourseID)
		if err != nil {
			handleGRPCError(w, err)
			return false, false
		}
		if member {
			return false, true
		}
	}
	Forbidden(w)
	return false, false
}

// GetLab возвращает конфигурацию и состояние лабораторной работы.
// @Summary Конфигурация лабораторной работы
// @Description Возвращает конфигурацию и состояние подготовки текущей версии. Преподавателю также доступны скрипты и диагностика подготовки. Студент может отправить решение при состоянии ready.
// @Tags Tasks
// @Produce json
// @Security BearerAuth
// @Param task_id query string true "UUID задания" format(uuid) extensions(x-example=5a430d16-851d-45a9-b55b-15838785adea)
// @Success 200 {object} tasks.LabDetails
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Лабораторная работа не найдена"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /tasks/lab [get]
func (s *Server) GetLab(w http.ResponseWriter, r *http.Request) {
	taskID := GetBody[tasks.GetTaskRequest](r.Context()).TaskID
	teacher, allowed := s.authorizeLab(w, r, taskID, labMember)
	if !allowed {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.Tasks.DefaultTimeout)
	defer cancel()
	lab, err := s.Tasks.Client.GetLab(ctx, &pb.GetLabRequest{TaskId: taskID, IncludeTeacherFields: teacher})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	WriteJSON(w, tasks.NewLabDetails(lab), http.StatusOK)
}

// GetLabTemplates возвращает каталог шаблонов и образов для лабораторных работ.
// @Summary Каталог шаблонов лабораторных работ
// @Description Возвращает шаблоны и список доступных базовых образов для каждого шаблона.
// @Tags Tasks
// @Produce json
// @Security BearerAuth
// @Success 200 {object} tasks.LabTemplatesResponse
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /tasks/lab/templates [get]
func (s *Server) GetLabTemplates(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.Tasks.DefaultTimeout)
	defer cancel()
	resp, err := s.Tasks.Client.ListLabTemplates(ctx, &pb.ListLabTemplatesRequest{})
	if err != nil {
		logger.Error(ctx, "Tasks.ListLabTemplates failed", slog.Any("error", err))
		handleGRPCError(w, err)
		return
	}
	result := tasks.LabTemplatesResponse{Templates: make([]tasks.LabTemplate, 0, len(resp.Templates))}
	for _, template := range resp.Templates {
		result.Templates = append(result.Templates, tasks.LabTemplate{
			ID: template.Id, Title: template.Title, Images: append([]string{}, template.Images...),
		})
	}
	WriteJSON(w, result, http.StatusOK)
}

// ResetLabCheckpoint ставит подготовку следующей версии стенда в очередь.
// @Summary Пересоздание контрольной точки лабораторной работы
// @Description Преподаватель ставит подготовку следующей версии стенда в очередь. Ответ содержит номер новой версии и состояние not_prepared. Текущие попытки сохраняют свою версию. Новые сдачи доступны после перехода новой версии в ready.
// @Tags Tasks
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body tasks.GetTaskRequest true "UUID задания"
// @Success 200 {object} tasks.ResetLabCheckpointResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Лабораторная работа не найдена"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /tasks/lab/checkpoint/reset [post]
func (s *Server) ResetLabCheckpoint(w http.ResponseWriter, r *http.Request) {
	taskID := GetBody[tasks.GetTaskRequest](r.Context()).TaskID
	if _, allowed := s.authorizeLab(w, r, taskID, labTeacher); !allowed {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.Tasks.DefaultTimeout)
	defer cancel()
	resp, err := s.Tasks.Client.ResetLabCheckpoint(ctx, &pb.LabTaskRequest{TaskId: taskID})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	WriteJSON(w, tasks.ResetLabCheckpointResponse{
		CheckpointVersion: resp.CheckpointVersion, ProvisioningStatus: resp.ProvisioningStatus,
	}, http.StatusOK)
}

// SubmitLab ставит попытку сдачи лабораторной работы в очередь.
// @Summary Сдача лабораторной работы
// @Description Студент отправляет URL публичного репозитория GitHub и при необходимости SHA коммита и содержимое .env. В корне репозитория требуется Makefile с целью make start. Ответ 202 означает, что попытка поставлена в очередь. Статус попытки доступен через GET /api/tasks/lab/attempts.
// @Tags Tasks
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body tasks.SubmitLabRequest true "Данные для сдачи лабораторной работы"
// @Success 202 {object} tasks.LabAttempt
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Лабораторная работа не найдена"
// @Failure 409 {object} ErrorResponse "Стенд не готов или уже есть активная попытка"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /tasks/lab/submit [post]
func (s *Server) SubmitLab(w http.ResponseWriter, r *http.Request) {
	body := GetBody[tasks.SubmitLabRequest](r.Context())
	if _, allowed := s.authorizeLab(w, r, body.TaskID, labStudent); !allowed {
		return
	}
	claims, ok := GetClaims(r.Context())
	if !ok {
		Unauthorized(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.Tasks.DefaultTimeout)
	defer cancel()
	attempt, err := s.Tasks.Client.SubmitLab(ctx, &pb.SubmitLabRequest{
		TaskId: body.TaskID, StudentId: claims.UserID, RepositoryUrl: body.RepositoryURL,
		Revision: body.Revision, EnvFile: body.EnvFile,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	WriteJSON(w, tasks.NewLabAttempt(attempt), http.StatusAccepted)
}

// GetLabAttempts возвращает историю сдач лабораторной работы.
// @Summary История попыток лабораторной работы
// @Description Возвращает попытки от новых к старым. Студент видит свои попытки, преподаватель курса видит попытки всех студентов. Во время проверки для отображения прогресса доступны phase, test_number и test_total. Итоговый балл по шкале задания доступен через GET /api/tasks/student-tasks или GET /api/tasks/student-statuses.
// @Tags Tasks
// @Produce json
// @Security BearerAuth
// @Param task_id query string true "UUID задания" format(uuid) extensions(x-example=5a430d16-851d-45a9-b55b-15838785adea)
// @Success 200 {object} tasks.LabAttemptsResponse
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Лабораторная работа не найдена"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /tasks/lab/attempts [get]
func (s *Server) GetLabAttempts(w http.ResponseWriter, r *http.Request) {
	taskID := GetBody[tasks.GetTaskRequest](r.Context()).TaskID
	teacher, allowed := s.authorizeLab(w, r, taskID, labMember)
	if !allowed {
		return
	}
	req := &pb.ListLabAttemptsRequest{TaskId: taskID}
	if !teacher {
		claims, ok := GetClaims(r.Context())
		if !ok {
			Unauthorized(w)
			return
		}
		req.StudentId = &claims.UserID
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.Tasks.DefaultTimeout)
	defer cancel()
	resp, err := s.Tasks.Client.ListLabAttempts(ctx, req)
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	result := tasks.LabAttemptsResponse{Attempts: make([]tasks.LabAttempt, 0, len(resp.Attempts))}
	for _, attempt := range resp.Attempts {
		result.Attempts = append(result.Attempts, tasks.NewLabAttempt(attempt))
	}
	WriteJSON(w, result, http.StatusOK)
}

// GradeTask сохраняет ручную оценку студента.
// @Summary Выставление оценки за задание
// @Description Преподаватель курса выставляет балл от 0 до максимума задания и отметку completed. Ручная оценка лабораторной работы имеет приоритет над автоматической.
// @Tags Tasks
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body tasks.GradeTaskRequest true "Оценка студента"
// @Success 200 {object} tasks.TaskStatus
// @Failure 400 {object} ErrorResponse "Некорректные данные"
// @Failure 401 {object} ErrorResponse "Требуется авторизация"
// @Failure 403 {object} ErrorResponse "Доступ запрещён"
// @Failure 404 {object} ErrorResponse "Задание не найдено или студент не записан на курс"
// @Failure 409 {object} ErrorResponse "У задания не задан максимальный балл"
// @Failure 500 {object} ErrorResponse "Внутренняя ошибка сервера"
// @Failure 503 {object} ErrorResponse "Сервис недоступен"
// @Router /tasks/task/grade [patch]
func (s *Server) GradeTask(w http.ResponseWriter, r *http.Request) {
	body := GetBody[tasks.GradeTaskRequest](r.Context())
	if body.Score == nil || body.Completed == nil {
		BadRequest(w, "score and completed are required")
		return
	}
	if _, allowed := s.authorizeLab(w, r, body.TaskID, labTeacher); !allowed {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.Tasks.DefaultTimeout)
	defer cancel()
	grade, err := s.Tasks.Client.GradeTask(ctx, &pb.GradeTaskRequest{
		TaskId: body.TaskID, StudentId: body.StudentID, Score: *body.Score, Completed: *body.Completed,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	WriteJSON(w, tasks.TaskStatus{
		StudentID: grade.StudentId, Completed: grade.Completed, Score: grade.Score, MaxScore: grade.MaxScore,
	}, http.StatusOK)
}
