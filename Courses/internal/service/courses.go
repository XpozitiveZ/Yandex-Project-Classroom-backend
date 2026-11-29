package service

import (
	"Classroom/Courses/internal/domain"
	"Classroom/Courses/internal/dto"
	"Classroom/Courses/pkg/events"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

type CourseRepo interface {
	Create(ctx context.Context, dto dto.CreateCourseDTO) (domain.Course, error)
	GetByID(ctx context.Context, courseID string) (domain.Course, error)
	Update(ctx context.Context, dto dto.UpdateCourseDTO) (domain.Course, error)
	Delete(ctx context.Context, courseID string) (domain.Course, error)

	ListByStudentID(ctx context.Context, teacherID string) ([]domain.Course, error)
	ListByTeacherID(ctx context.Context, teacherID string) ([]domain.Course, error)

	ListCourseStudents(ctx context.Context, courseID string, index, limit int32) ([]domain.Student, int32, error)
	EnrollUser(ctx context.Context, courseID, studentID string) (domain.Enrollment, error)
	ExpelUser(ctx context.Context, courseID, studentID string) (domain.Enrollment, error)

	ListPublic(ctx context.Context, userID string, q *string, index, limit int32) ([]domain.PublicCourse, int32, error)
	JoinPublic(ctx context.Context, courseID, userID string) (domain.Enrollment, error)

	CreateInvite(ctx context.Context, p domain.CreateInviteParams) error
	RevokeInvite(ctx context.Context, courseID, code string) error
	JoinByCode(ctx context.Context, code, userID string) (domain.Enrollment, error)
	HaveSharedCourse(ctx context.Context, userA, userB string) (bool, error)

	IsTeacher(ctx context.Context, courseID, teacherID string) (bool, error)
	IsMember(ctx context.Context, courseID, userID string) (bool, error)
}

type Producer interface {
	PublishUserEnrolled(event events.UserEnrolled) error
	PublishUserExpelled(event events.UserExpelled) error
}

type CoursesService struct {
	logger   *slog.Logger
	repo     CourseRepo
	producer Producer
}

func NewCoursesService(logger *slog.Logger, repo CourseRepo, producer Producer) *CoursesService {
	return &CoursesService{repo: repo, logger: logger, producer: producer}
}

func (s *CoursesService) Create(ctx context.Context, payload dto.CreateCourseDTO) (domain.Course, error) {
	course, err := s.repo.Create(ctx, payload)
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to create course: %w", err)
	}

	s.logger.Info("course created", "id", course.ID, "title", course.Title)
	return course, nil
}

func (s *CoursesService) Get(ctx context.Context, courseID, userID string) (domain.Course, error) {
	return s.repo.GetByID(ctx, courseID)
}

func (s *CoursesService) Update(ctx context.Context, payload dto.UpdateCourseDTO) (domain.Course, error) {
	course, err := s.repo.Update(ctx, payload)
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to update course: %w", err)
	}

	s.logger.Info("course updated", "id", course.ID, "title", course.Title)
	return course, nil
}

func (s *CoursesService) Delete(ctx context.Context, courseID string) (domain.Course, error) {
	course, err := s.repo.Delete(ctx, courseID)
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to delete course: %w", err)
	}

	s.logger.Info("course deleted", "id", course.ID, "title", course.Title)
	return course, nil
}

func (s *CoursesService) Enroll(ctx context.Context, courseID, userID string) (domain.Enrollment, error) {
	enrollment, err := s.repo.EnrollUser(ctx, courseID, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to enroll user: %w", err)
	}

	err = s.producer.PublishUserEnrolled(events.UserEnrolled{
		CourseID: enrollment.CourseID,
		UserID:   enrollment.StudentID,
	})
	if err != nil {
		s.logger.Error("failed to publish user enrolled event", "error", err)
	}

	s.logger.Info("user enrolled", "course_id", enrollment.CourseID, "student_id", enrollment.StudentID)
	return enrollment, nil
}

func (s *CoursesService) Expel(ctx context.Context, courseID, userID string) (domain.Enrollment, error) {
	enrollment, err := s.repo.ExpelUser(ctx, courseID, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to expel user: %w", err)
	}

	err = s.producer.PublishUserExpelled(events.UserExpelled{
		CourseID: enrollment.CourseID,
		UserID:   enrollment.StudentID,
	})
	if err != nil {
		s.logger.Error("failed to publish user expelled event", "error", err)
	}

	s.logger.Info("user expelled", "course_id", enrollment.CourseID, "student_id", enrollment.StudentID)
	return enrollment, nil
}

func (s *CoursesService) IsTeacher(ctx context.Context, courseID, userID string) (bool, error) {
	isTeacher, err := s.repo.IsTeacher(ctx, courseID, userID)
	if err != nil {
		return false, fmt.Errorf("%w: %v", domain.ErrCheckTeacher, err)
	}
	return isTeacher, nil
}

func (s *CoursesService) IsMember(ctx context.Context, courseID, userID string) (bool, error) {
	isMember, err := s.repo.IsMember(ctx, courseID, userID)
	if err != nil {
		return false, fmt.Errorf("%w: %v", domain.ErrCheckMember, err)
	}
	if isMember {
		return true, nil
	}

	isTeacher, err := s.repo.IsTeacher(ctx, courseID, userID)
	if err != nil {
		return false, fmt.Errorf("%w: %v", domain.ErrCheckTeacher, err)
	}
	return isTeacher, nil
}

func (s *CoursesService) ListForUser(ctx context.Context, userID string) ([]domain.Course, error) {
	studentCourses, err := s.repo.ListByStudentID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get courses by student: %w", err)
	}

	teacherCourses, err := s.repo.ListByTeacherID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get courses by teacher: %w", err)
	}

	courses := make([]domain.Course, 0, len(teacherCourses)+len(studentCourses))
	courses = append(courses, teacherCourses...)
	courses = append(courses, studentCourses...)

	slices.SortFunc(courses, func(a, b domain.Course) int {
		if a.CreatedAt.Before(b.CreatedAt) {
			return 1
		}
		return -1
	})

	return courses, nil
}

func (s *CoursesService) ListByStudent(ctx context.Context, studentID string) ([]domain.Course, error) {
	courses, err := s.repo.ListByStudentID(ctx, studentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get courses by student: %w", err)
	}
	return courses, nil
}

func (s *CoursesService) ListByTeacher(ctx context.Context, teacherID string) ([]domain.Course, error) {
	courses, err := s.repo.ListByTeacherID(ctx, teacherID)
	if err != nil {
		return nil, fmt.Errorf("failed to get courses by teacher: %w", err)
	}
	return courses, nil
}

func (s *CoursesService) ListStudents(ctx context.Context, courseID string, index, limit int32) ([]domain.Student, int32, error) {
	students, total, err := s.repo.ListCourseStudents(ctx, courseID, index, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get course students: %w", err)
	}
	return students, total, nil
}

func (s *CoursesService) Leave(ctx context.Context, courseID, userID string) (domain.Enrollment, error) {
	isTeacher, err := s.repo.IsTeacher(ctx, courseID, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("%w: %v", domain.ErrCheckTeacher, err)
	}
	if isTeacher {
		return domain.Enrollment{}, domain.ErrTeacherCannotLeave
	}
	return s.Expel(ctx, courseID, userID)
}

func (s *CoursesService) CreateInvite(ctx context.Context, courseID, userID string, expiresAt *time.Time, maxUses *int32) (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed to generate invite code: %w", err)
	}
	code := hex.EncodeToString(buf)

	err := s.repo.CreateInvite(ctx, domain.CreateInviteParams{
		CourseID:  courseID,
		CreatedBy: userID,
		Code:      code,
		ExpiresAt: expiresAt,
		MaxUses:   maxUses,
	})
	if err != nil {
		return "", fmt.Errorf("failed to create invite: %w", err)
	}

	s.logger.Info("invite created", "course_id", courseID)
	return code, nil
}

func (s *CoursesService) RevokeInvite(ctx context.Context, courseID, code string) error {
	if err := s.repo.RevokeInvite(ctx, courseID, code); err != nil {
		return fmt.Errorf("failed to revoke invite: %w", err)
	}
	return nil
}

func (s *CoursesService) JoinByCode(ctx context.Context, code, userID string) (domain.Enrollment, error) {
	enrollment, err := s.repo.JoinByCode(ctx, code, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to join by code: %w", err)
	}

	if err := s.producer.PublishUserEnrolled(events.UserEnrolled{
		CourseID: enrollment.CourseID,
		UserID:   enrollment.StudentID,
	}); err != nil {
		s.logger.Error("failed to publish user enrolled event", "error", err)
	}

	s.logger.Info("user joined by code", "course_id", enrollment.CourseID, "student_id", enrollment.StudentID)
	return enrollment, nil
}

func (s *CoursesService) HaveSharedCourse(ctx context.Context, userA, userB string) (bool, error) {
	if userA == userB {
		return true, nil
	}
	shared, err := s.repo.HaveSharedCourse(ctx, userA, userB)
	if err != nil {
		return false, fmt.Errorf("failed to check shared course: %w", err)
	}
	return shared, nil
}

func (s *CoursesService) ListPublic(ctx context.Context, userID string, q *string, index, limit int32) ([]domain.PublicCourse, int32, error) {
	courses, total, err := s.repo.ListPublic(ctx, userID, q, index, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list public courses: %w", err)
	}
	return courses, total, nil
}

func (s *CoursesService) JoinPublic(ctx context.Context, courseID, userID string) (domain.Enrollment, error) {
	enrollment, err := s.repo.JoinPublic(ctx, courseID, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to join public course: %w", err)
	}

	if err := s.producer.PublishUserEnrolled(events.UserEnrolled{
		CourseID: enrollment.CourseID,
		UserID:   enrollment.StudentID,
	}); err != nil {
		s.logger.Error("failed to publish user enrolled event", "error", err)
	}
	return enrollment, nil
}
