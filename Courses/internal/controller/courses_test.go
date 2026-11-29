package controller_test

import (
	"Classroom/Courses/internal/controller"
	mocks "Classroom/Courses/internal/controller/mocks"
	"Classroom/Courses/internal/domain"
	pb "Classroom/Courses/pkg/api/courses"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func newController(svc *mocks.MockCoursesService) pb.CoursesServiceServer {
	return controller.NewCoursesController(slog.Default(), svc)
}

func TestCoursesController_CreateCourse(t *testing.T) {
	t.Run("invalid payload is rejected before the service", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)

		_, err := newController(svc).CreateCourse(context.Background(), &pb.CreateCourseRequest{
			UserId: uuid.NewString(),
		})

		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("service failure becomes Internal", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().Create(mock.Anything, mock.Anything).
			Return(domain.Course{}, errors.New("db is down"))

		_, err := newController(svc).CreateCourse(context.Background(), &pb.CreateCourseRequest{
			UserId: uuid.NewString(), Title: "title", Description: "description",
		})

		assert.Equal(t, codes.Internal, status.Code(err))
		assert.Equal(t, "failed to create course", status.Convert(err).Message())
	})
}

func TestCoursesController_GetCourse(t *testing.T) {
	courseID := uuid.NewString()
	userID := uuid.NewString()

	testCases := []struct {
		name    string
		svcErr  error
		wantErr codes.Code
		message string
	}{
		{name: "success"},
		{name: "missing course", svcErr: domain.ErrNotFound, wantErr: codes.NotFound, message: "course not found"},
		{name: "storage failure", svcErr: errors.New("boom"), wantErr: codes.Internal, message: "failed to get course"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockCoursesService(t)
			svc.EXPECT().Get(mock.Anything, courseID, userID).
				Return(domain.Course{ID: courseID, TeacherID: userID}, tc.svcErr)

			_, err := newController(svc).GetCourse(context.Background(), &pb.GetCourseRequest{
				CourseId: courseID, UserId: userID,
			})

			if tc.wantErr == codes.OK {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Equal(t, tc.wantErr, status.Code(err))
			assert.Equal(t, tc.message, status.Convert(err).Message())
		})
	}

	t.Run("invalid ids never reach the service", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)

		_, err := newController(svc).GetCourse(context.Background(), &pb.GetCourseRequest{
			CourseId: "not-a-uuid", UserId: userID,
		})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Equal(t, "invalid course id", status.Convert(err).Message())

		_, err = newController(svc).GetCourse(context.Background(), &pb.GetCourseRequest{
			CourseId: courseID, UserId: "not-a-uuid",
		})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Equal(t, "invalid user id", status.Convert(err).Message())
	})
}

func TestCoursesController_IsMember(t *testing.T) {
	courseID := uuid.NewString()
	userID := uuid.NewString()

	t.Run("success", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().IsMember(mock.Anything, courseID, userID).Return(true, nil)

		resp, err := newController(svc).IsMember(context.Background(), &pb.IsMemberRequest{
			CourseId: courseID, UserId: userID,
		})
		require.NoError(t, err)
		assert.True(t, resp.IsMember)
	})

	t.Run("teacher lookup failure keeps its own message", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().IsMember(mock.Anything, courseID, userID).
			Return(false, domain.ErrCheckTeacher)

		_, err := newController(svc).IsMember(context.Background(), &pb.IsMemberRequest{
			CourseId: courseID, UserId: userID,
		})
		assert.Equal(t, codes.Internal, status.Code(err))
		assert.Equal(t, "failed to check teacher", status.Convert(err).Message())
	})

	t.Run("membership lookup failure uses the generic message", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().IsMember(mock.Anything, courseID, userID).
			Return(false, domain.ErrCheckMember)

		_, err := newController(svc).IsMember(context.Background(), &pb.IsMemberRequest{
			CourseId: courseID, UserId: userID,
		})
		assert.Equal(t, codes.Internal, status.Code(err))
		assert.Equal(t, "failed to check member", status.Convert(err).Message())
	})
}

func TestCoursesController_GetCourseStudents(t *testing.T) {
	courseID := uuid.NewString()

	svc := mocks.NewMockCoursesService(t)
	svc.EXPECT().ListStudents(mock.Anything, courseID, int32(0), int32(20)).
		Return([]domain.Student{
			{UserID: "s-1", Email: "a@b.c", FirstName: "A", LastName: "B"},
			{UserID: "s-2", Email: "d@e.f", FirstName: "D", LastName: "E"},
		}, int32(7), nil)

	resp, err := newController(svc).GetCourseStudents(context.Background(), &pb.GetCourseStudentsRequest{
		CourseId: courseID, Index: 0, Limit: 20,
	})
	require.NoError(t, err)

	assert.Len(t, resp.Students, 2)
	assert.Equal(t, int32(7), resp.Total)
	assert.Equal(t, int32(2), resp.Index, "index is advanced by the number of returned students")
	assert.Equal(t, "a@b.c", resp.Students[0].Email)
}

func TestCoursesController_EnrollUser(t *testing.T) {
	courseID := uuid.NewString()
	userID := uuid.NewString()

	t.Run("success", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().Enroll(mock.Anything, courseID, userID).
			Return(domain.Enrollment{CourseID: courseID, StudentID: userID}, nil)

		resp, err := newController(svc).EnrollUser(context.Background(), &pb.EnrollUserRequest{
			CourseId: courseID, UserId: userID,
		})
		require.NoError(t, err)
		assert.Equal(t, courseID, resp.Enrollment.CourseId)
	})

	t.Run("invalid user id", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)

		_, err := newController(svc).EnrollUser(context.Background(), &pb.EnrollUserRequest{
			CourseId: courseID, UserId: "nope",
		})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Equal(t, "invalid user id", status.Convert(err).Message())
	})
}

func TestCoursesController_ExpelUser(t *testing.T) {
	courseID := uuid.NewString()
	userID := uuid.NewString()

	t.Run("missing enrolment is NotFound", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().Expel(mock.Anything, courseID, userID).
			Return(domain.Enrollment{}, domain.ErrNotFound)

		_, err := newController(svc).ExpelUser(context.Background(), &pb.ExpelUserRequest{
			CourseId: courseID, UserId: userID,
		})
		assert.Equal(t, codes.NotFound, status.Code(err))
		assert.Equal(t, "enrollment not found", status.Convert(err).Message())
	})
}

func TestCoursesController_UpdateAndDeleteValidation(t *testing.T) {
	svc := mocks.NewMockCoursesService(t)
	c := newController(svc)

	_, err := c.UpdateCourse(context.Background(), &pb.UpdateCourseRequest{CourseId: "nope"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = c.DeleteCourse(context.Background(), &pb.DeleteCourseRequest{CourseId: "nope"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, "invalid course id", status.Convert(err).Message())
}

func TestCoursesController_GetCourses(t *testing.T) {
	userID := uuid.NewString()

	svc := mocks.NewMockCoursesService(t)
	svc.EXPECT().ListForUser(mock.Anything, userID).
		Return([]domain.Course{{ID: "c-1"}, {ID: "c-2"}}, nil)

	resp, err := newController(svc).GetCourses(context.Background(), &pb.GetCoursesRequest{UserId: userID})
	require.NoError(t, err)
	require.Len(t, resp.Courses, 2)
	assert.Equal(t, "c-1", resp.Courses[0].CourseId)
}

func TestCoursesController_JoinByCode(t *testing.T) {
	userID := uuid.NewString()

	testCases := []struct {
		name    string
		svcErr  error
		wantErr codes.Code
	}{
		{name: "success"},
		{name: "unknown code", svcErr: domain.ErrNotFound, wantErr: codes.NotFound},
		{name: "expired", svcErr: domain.ErrInviteExpired, wantErr: codes.OutOfRange},
		{name: "already member", svcErr: domain.ErrAlreadyMember, wantErr: codes.AlreadyExists},
		{name: "storage failure", svcErr: errors.New("boom"), wantErr: codes.Internal},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockCoursesService(t)
			svc.EXPECT().JoinByCode(mock.Anything, "code", userID).Return(domain.Enrollment{}, tc.svcErr)

			_, err := newController(svc).JoinByCode(context.Background(), &pb.JoinByCodeRequest{Code: "code", UserId: userID})
			assert.Equal(t, tc.wantErr, status.Code(err))
		})
	}
}

func TestCoursesController_LeaveCourse(t *testing.T) {
	courseID, userID := uuid.NewString(), uuid.NewString()

	t.Run("teacher cannot leave", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().Leave(mock.Anything, courseID, userID).Return(domain.Enrollment{}, domain.ErrTeacherCannotLeave)

		_, err := newController(svc).LeaveCourse(context.Background(), &pb.LeaveCourseRequest{CourseId: courseID, UserId: userID})
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
	})

	t.Run("not enrolled is not found", func(t *testing.T) {
		svc := mocks.NewMockCoursesService(t)
		svc.EXPECT().Leave(mock.Anything, courseID, userID).Return(domain.Enrollment{}, domain.ErrNotFound)

		_, err := newController(svc).LeaveCourse(context.Background(), &pb.LeaveCourseRequest{CourseId: courseID, UserId: userID})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})
}

func TestCoursesController_CreateInviteValidation(t *testing.T) {
	courseID, userID := uuid.NewString(), uuid.NewString()
	past := timestamppb.New(time.Now().Add(-time.Hour))
	zero := int32(0)

	for name, req := range map[string]*pb.CreateInviteRequest{
		"past expiry":  {CourseId: courseID, UserId: userID, ExpiresAt: past},
		"zero max use": {CourseId: courseID, UserId: userID, MaxUses: &zero},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newController(mocks.NewMockCoursesService(t)).CreateInvite(context.Background(), req)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}
