package controller

import (
	"Classroom/Courses/internal/domain"
	"Classroom/Courses/internal/dto"
	pb "Classroom/Courses/pkg/api/courses"
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-playground/validator/v10"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
)

type CoursesService interface {
	Create(ctx context.Context, payload dto.CreateCourseDTO) (domain.Course, error)
	Get(ctx context.Context, courseID, userID string) (domain.Course, error)
	Update(ctx context.Context, payload dto.UpdateCourseDTO) (domain.Course, error)
	Delete(ctx context.Context, courseID string) (domain.Course, error)

	Enroll(ctx context.Context, courseID, userID string) (domain.Enrollment, error)
	Expel(ctx context.Context, courseID, userID string) (domain.Enrollment, error)

	ListPublic(ctx context.Context, userID string, q *string, index, limit int32) ([]domain.PublicCourse, int32, error)
	JoinPublic(ctx context.Context, courseID, userID string) (domain.Enrollment, error)
	Leave(ctx context.Context, courseID, userID string) (domain.Enrollment, error)
	CreateInvite(ctx context.Context, courseID, userID string, expiresAt *time.Time, maxUses *int32) (string, error)
	RevokeInvite(ctx context.Context, courseID, code string) error
	JoinByCode(ctx context.Context, code, userID string) (domain.Enrollment, error)
	HaveSharedCourse(ctx context.Context, userA, userB string) (bool, error)

	IsTeacher(ctx context.Context, courseID, userID string) (bool, error)
	IsMember(ctx context.Context, courseID, userID string) (bool, error)

	ListForUser(ctx context.Context, userID string) ([]domain.Course, error)
	ListByStudent(ctx context.Context, studentID string) ([]domain.Course, error)
	ListByTeacher(ctx context.Context, teacherID string) ([]domain.Course, error)
	ListStudents(ctx context.Context, courseID string, index, limit int32) ([]domain.Student, int32, error)
}

type coursesController struct {
	svc      CoursesService
	logger   *slog.Logger
	validate *validator.Validate
	pb.UnimplementedCoursesServiceServer
}

func NewCoursesController(logger *slog.Logger, svc CoursesService) *coursesController {
	validate := validator.New()
	return &coursesController{svc: svc, logger: logger, validate: validate}
}

func (c *coursesController) Init(srv *grpc.Server) {
	pb.RegisterCoursesServiceServer(srv, c)
}

func (c *coursesController) CreateCourse(ctx context.Context, req *pb.CreateCourseRequest) (*pb.CreateCourseResponse, error) {
	payload := dto.CreateCourseDTO{
		TeacherID:   req.UserId,
		Title:       req.Title,
		Description: req.Description,
		Visibility:  req.Visibility,
		Public:      req.Public,
		StartTime:   timestampToTime(req.StartTime),
		EndTime:     timestampToTime(req.EndTime),
	}

	if err := c.validate.Struct(payload); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}

	course, err := c.svc.Create(ctx, payload)
	if err != nil {
		c.logger.Error("failed to create course", "error", err)
		return nil, status.Error(codes.Internal, "failed to create course")
	}

	return &pb.CreateCourseResponse{Course: courseToPb(course)}, nil
}

func (c *coursesController) GetCourse(ctx context.Context, req *pb.GetCourseRequest) (*pb.GetCourseResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	course, err := c.svc.Get(ctx, req.CourseId, req.UserId)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, status.Error(codes.NotFound, "course not found")
	case err != nil:
		c.logger.Error("failed to get course", "error", err)
		return nil, status.Error(codes.Internal, "failed to get course")
	}

	return &pb.GetCourseResponse{Course: courseToPb(course)}, nil
}

func (c *coursesController) UpdateCourse(ctx context.Context, req *pb.UpdateCourseRequest) (*pb.UpdateCourseResponse, error) {
	payload := dto.UpdateCourseDTO{
		ID:          req.CourseId,
		Title:       req.Title,
		Description: req.Description,
		Visibility:  req.Visibility,
		Public:      req.Public,
		StartTime:   timestampToTime(req.StartTime),
		EndTime:     timestampToTime(req.EndTime),
	}

	if err := c.validate.Struct(payload); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}

	course, err := c.svc.Update(ctx, payload)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "course not found")
	}
	if err != nil {
		c.logger.Error("failed to update course", "error", err)
		return nil, status.Error(codes.Internal, "failed to update course")
	}

	return &pb.UpdateCourseResponse{Course: courseToPb(course)}, nil
}

func (c *coursesController) DeleteCourse(ctx context.Context, req *pb.DeleteCourseRequest) (*pb.DeleteCourseResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}

	course, err := c.svc.Delete(ctx, req.CourseId)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "course not found")
	}
	if err != nil {
		c.logger.Error("failed to delete course", "error", err)
		return nil, status.Error(codes.Internal, "failed to delete course")
	}

	return &pb.DeleteCourseResponse{Course: courseToPb(course)}, nil
}

func (c *coursesController) EnrollUser(ctx context.Context, req *pb.EnrollUserRequest) (*pb.EnrollUserResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	enrollment, err := c.svc.Enroll(ctx, req.CourseId, req.UserId)
	if err != nil {
		c.logger.Error("failed to enroll user", "error", err)
		return nil, status.Error(codes.Internal, "failed to enroll user")
	}

	return &pb.EnrollUserResponse{Enrollment: enrollmentToPb(enrollment)}, nil
}

func (c *coursesController) ExpelUser(ctx context.Context, req *pb.ExpelUserRequest) (*pb.ExpelUserResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	enrollment, err := c.svc.Expel(ctx, req.CourseId, req.UserId)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "enrollment not found")
	}
	if err != nil {
		c.logger.Error("failed to expel user", "error", err)
		return nil, status.Error(codes.Internal, "failed to expel user")
	}

	return &pb.ExpelUserResponse{Enrollment: enrollmentToPb(enrollment)}, nil
}

func (c *coursesController) IsTeacher(ctx context.Context, req *pb.IsTeacherRequest) (*pb.IsTeacherResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	isTeacher, err := c.svc.IsTeacher(ctx, req.CourseId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to check teacher")
	}

	return &pb.IsTeacherResponse{IsTeacher: isTeacher}, nil
}

func (c *coursesController) IsMember(ctx context.Context, req *pb.IsMemberRequest) (*pb.IsMemberResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	isMember, err := c.svc.IsMember(ctx, req.CourseId, req.UserId)
	if errors.Is(err, domain.ErrCheckTeacher) {
		return nil, status.Error(codes.Internal, "failed to check teacher")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to check member")
	}

	return &pb.IsMemberResponse{IsMember: isMember}, nil
}

func (c *coursesController) GetCourses(ctx context.Context, req *pb.GetCoursesRequest) (*pb.GetCoursesResponse, error) {
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	courses, err := c.svc.ListForUser(ctx, req.UserId)
	if err != nil {
		c.logger.Error("failed to get courses", "error", err)
		return nil, status.Error(codes.Internal, "failed to get courses")
	}

	return &pb.GetCoursesResponse{Courses: coursesToPb(courses)}, nil
}

func (c *coursesController) GetCoursesByStudent(ctx context.Context, req *pb.GetCoursesByStudentRequest) (*pb.GetCoursesResponse, error) {
	if err := c.validate.Var(req.StudentId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid student id")
	}

	courses, err := c.svc.ListByStudent(ctx, req.StudentId)
	if err != nil {
		c.logger.Error("failed to get courses by student", "error", err)
		return nil, status.Error(codes.Internal, "failed to get courses by student")
	}

	return &pb.GetCoursesResponse{Courses: coursesToPb(courses)}, nil
}

func (c *coursesController) GetCoursesByTeacher(ctx context.Context, req *pb.GetCoursesByTeacherRequest) (*pb.GetCoursesResponse, error) {
	if err := c.validate.Var(req.TeacherId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid teacher id")
	}

	courses, err := c.svc.ListByTeacher(ctx, req.TeacherId)
	if err != nil {
		c.logger.Error("failed to get courses by teacher", "error", err)
		return nil, status.Error(codes.Internal, "failed to get courses by teacher")
	}

	return &pb.GetCoursesResponse{Courses: coursesToPb(courses)}, nil
}

func (c *coursesController) GetCourseStudents(ctx context.Context, req *pb.GetCourseStudentsRequest) (*pb.GetCourseStudentsResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}

	students, total, err := c.svc.ListStudents(ctx, req.CourseId, req.Index, req.Limit)
	if err != nil {
		c.logger.Error("failed to get course students", "error", err)
		return nil, status.Error(codes.Internal, "failed to get course students")
	}

	pbStudents := make([]*pb.Student, len(students))
	for i, s := range students {
		pbStudents[i] = &pb.Student{
			UserId:    s.UserID,
			Email:     s.Email,
			FirstName: s.FirstName,
			LastName:  s.LastName,
		}
	}

	return &pb.GetCourseStudentsResponse{
		Students: pbStudents,
		Total:    total,
		Index:    req.Index + int32(len(pbStudents)),
	}, nil
}

func (c *coursesController) LeaveCourse(ctx context.Context, req *pb.LeaveCourseRequest) (*pb.LeaveCourseResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	enrollment, err := c.svc.Leave(ctx, req.CourseId, req.UserId)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, status.Error(codes.NotFound, "enrollment not found")
	case errors.Is(err, domain.ErrTeacherCannotLeave):
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	case err != nil:
		c.logger.Error("failed to leave course", "error", err)
		return nil, status.Error(codes.Internal, "failed to leave course")
	}

	return &pb.LeaveCourseResponse{Enrollment: enrollmentToPb(enrollment)}, nil
}

func (c *coursesController) CreateInvite(ctx context.Context, req *pb.CreateInviteRequest) (*pb.CreateInviteResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}
	expiresAt := timestampToTime(req.ExpiresAt)
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return nil, status.Error(codes.InvalidArgument, "expires_at must be in the future")
	}
	if req.MaxUses != nil && req.GetMaxUses() < 1 {
		return nil, status.Error(codes.InvalidArgument, "max_uses must be positive")
	}

	code, err := c.svc.CreateInvite(ctx, req.CourseId, req.UserId, expiresAt, req.MaxUses)
	if err != nil {
		c.logger.Error("failed to create invite", "error", err)
		return nil, status.Error(codes.Internal, "failed to create invite")
	}

	return &pb.CreateInviteResponse{Code: code}, nil
}

func (c *coursesController) RevokeInvite(ctx context.Context, req *pb.RevokeInviteRequest) (*pb.RevokeInviteResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.Code, "required"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid code")
	}

	err := c.svc.RevokeInvite(ctx, req.CourseId, req.Code)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "invite not found")
	}
	if err != nil {
		c.logger.Error("failed to revoke invite", "error", err)
		return nil, status.Error(codes.Internal, "failed to revoke invite")
	}

	return &pb.RevokeInviteResponse{}, nil
}

func (c *coursesController) JoinByCode(ctx context.Context, req *pb.JoinByCodeRequest) (*pb.JoinByCodeResponse, error) {
	if err := c.validate.Var(req.Code, "required"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid code")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	enrollment, err := c.svc.JoinByCode(ctx, req.Code, req.UserId)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, status.Error(codes.NotFound, "invite not found")
	case errors.Is(err, domain.ErrInviteExpired):
		return nil, status.Error(codes.OutOfRange, "invite is expired")
	case errors.Is(err, domain.ErrAlreadyMember):
		return nil, status.Error(codes.AlreadyExists, "already a member of the course")
	case err != nil:
		c.logger.Error("failed to join by code", "error", err)
		return nil, status.Error(codes.Internal, "failed to join by code")
	}

	return &pb.JoinByCodeResponse{Enrollment: enrollmentToPb(enrollment)}, nil
}

func (c *coursesController) HaveSharedCourse(ctx context.Context, req *pb.HaveSharedCourseRequest) (*pb.HaveSharedCourseResponse, error) {
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}
	if err := c.validate.Var(req.OtherUserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid other user id")
	}

	shared, err := c.svc.HaveSharedCourse(ctx, req.UserId, req.OtherUserId)
	if err != nil {
		c.logger.Error("failed to check shared course", "error", err)
		return nil, status.Error(codes.Internal, "failed to check shared course")
	}

	return &pb.HaveSharedCourseResponse{Shared: shared}, nil
}

func courseToPb(c domain.Course) *pb.Course {
	return &pb.Course{
		CourseId:    c.ID,
		TeacherId:   c.TeacherID,
		Title:       c.Title,
		Description: c.Description,
		Visibility:  c.Visibility,
		Public:      c.Public,
		StartTime:   timeToTimestamp(c.StartTime),
		EndTime:     timeToTimestamp(c.EndTime),
		CreatedAt:   timestamppb.New(c.CreatedAt),
	}
}

func coursesToPb(courses []domain.Course) []*pb.Course {
	result := make([]*pb.Course, len(courses))
	for i, c := range courses {
		result[i] = courseToPb(c)
	}
	return result
}

func enrollmentToPb(e domain.Enrollment) *pb.Enrollment {
	return &pb.Enrollment{
		CourseId:   e.CourseID,
		StudentId:  e.StudentID,
		EnrolledAt: timestamppb.New(e.EnrolledAt),
	}
}

func timestampToTime(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func timeToTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func (c *coursesController) ListPublicCourses(ctx context.Context, req *pb.ListPublicCoursesRequest) (*pb.ListPublicCoursesResponse, error) {
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}
	if req.Index < 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid index")
	}
	limit := req.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return nil, status.Error(codes.InvalidArgument, "limit must be between 1 and 100")
	}

	items, total, err := c.svc.ListPublic(ctx, req.UserId, req.Q, req.Index, limit)
	if err != nil {
		c.logger.Error("failed to list public courses", "error", err)
		return nil, status.Error(codes.Internal, "failed to list public courses")
	}

	res := make([]*pb.PublicCourse, len(items))
	for i, it := range items {
		res[i] = &pb.PublicCourse{Course: courseToPb(it.Course), IsMember: it.IsMember}
	}
	return &pb.ListPublicCoursesResponse{Courses: res, Total: total}, nil
}

func (c *coursesController) JoinPublicCourse(ctx context.Context, req *pb.JoinPublicCourseRequest) (*pb.JoinPublicCourseResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.UserId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	enrollment, err := c.svc.JoinPublic(ctx, req.CourseId, req.UserId)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, status.Error(codes.NotFound, "course not found")
	case errors.Is(err, domain.ErrAlreadyMember):
		return nil, status.Error(codes.AlreadyExists, "already a member of the course")
	case err != nil:
		c.logger.Error("failed to join public course", "error", err)
		return nil, status.Error(codes.Internal, "failed to join course")
	}
	return &pb.JoinPublicCourseResponse{Enrollment: enrollmentToPb(enrollment)}, nil
}
