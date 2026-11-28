package service_test

import (
	"Classroom/Courses/internal/domain"
	"Classroom/Courses/internal/dto"
	"Classroom/Courses/internal/service"
	mocks "Classroom/Courses/internal/service/mocks"
	"Classroom/Courses/pkg/events"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newService(repo *mocks.MockCourseRepo, pr *mocks.MockProducer) *service.CoursesService {
	return service.NewCoursesService(slog.Default(), repo, pr)
}

func TestCoursesService_Create(t *testing.T) {
	now := time.Now()

	testCases := []struct {
		name  string
		setup func(repo *mocks.MockCourseRepo)
		check func(t *testing.T, got domain.Course, err error)
	}{
		{
			name: "success",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().Create(mock.Anything, mock.Anything).
					Return(domain.Course{ID: "course-id", Title: "title", TeacherID: "user-id", CreatedAt: now}, nil)
			},
			check: func(t *testing.T, got domain.Course, err error) {
				require.NoError(t, err)
				assert.Equal(t, "course-id", got.ID)
				assert.Equal(t, "title", got.Title)
			},
		},
		{
			name: "repository error is propagated",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().Create(mock.Anything, mock.Anything).
					Return(domain.Course{}, errors.New("db is down"))
			},
			check: func(t *testing.T, _ domain.Course, err error) {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "failed to create course")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockCourseRepo(t)
			tc.setup(repo)

			got, err := newService(repo, nil).Create(context.Background(), dto.CreateCourseDTO{
				TeacherID:   uuid.NewString(),
				Title:       "title",
				Description: "description",
			})
			tc.check(t, got, err)
		})
	}
}

func TestCoursesService_Get(t *testing.T) {
	courseID := uuid.NewString()
	teacherID := uuid.NewString()
	studentID := uuid.NewString()

	testCases := []struct {
		name    string
		setup   func(repo *mocks.MockCourseRepo)
		userID  string
		wantErr error
	}{
		{
			name: "teacher sees a hidden course",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().GetByID(mock.Anything, courseID).
					Return(domain.Course{ID: courseID, TeacherID: teacherID, Visibility: false}, nil)
			},
			userID:  teacherID,
			wantErr: nil,
		},
		{
			name: "published course is visible to a student",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().GetByID(mock.Anything, courseID).
					Return(domain.Course{ID: courseID, TeacherID: teacherID, Visibility: true}, nil)
			},
			userID:  studentID,
			wantErr: nil,
		},
		{
			name: "hidden course is rejected",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().GetByID(mock.Anything, courseID).
					Return(domain.Course{ID: courseID, TeacherID: teacherID, Visibility: false}, nil)
			},
			userID:  studentID,
			wantErr: domain.ErrCourseHidden,
		},
		{
			name: "missing course is not found",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().GetByID(mock.Anything, courseID).
					Return(domain.Course{}, domain.ErrNotFound)
			},
			userID:  studentID,
			wantErr: domain.ErrNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockCourseRepo(t)
			tc.setup(repo)

			_, err := newService(repo, nil).Get(context.Background(), courseID, tc.userID)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCoursesService_Update(t *testing.T) {
	courseID := uuid.NewString()
	title := "new title"

	testCases := []struct {
		name    string
		setup   func(repo *mocks.MockCourseRepo)
		wantErr error
	}{
		{
			name: "success",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().Update(mock.Anything, mock.Anything).
					Return(domain.Course{ID: courseID, Title: title}, nil)
			},
		},
		{
			name: "not found",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().Update(mock.Anything, mock.Anything).
					Return(domain.Course{}, domain.ErrNotFound)
			},
			wantErr: domain.ErrNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockCourseRepo(t)
			tc.setup(repo)

			_, err := newService(repo, nil).Update(context.Background(), dto.UpdateCourseDTO{ID: courseID, Title: &title})
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCoursesService_Delete(t *testing.T) {
	courseID := uuid.NewString()

	testCases := []struct {
		name    string
		setup   func(repo *mocks.MockCourseRepo)
		wantErr error
	}{
		{
			name: "success",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().Delete(mock.Anything, courseID).
					Return(domain.Course{ID: courseID}, nil)
			},
		},
		{
			name: "not found",
			setup: func(repo *mocks.MockCourseRepo) {
				repo.EXPECT().Delete(mock.Anything, courseID).
					Return(domain.Course{}, domain.ErrNotFound)
			},
			wantErr: domain.ErrNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockCourseRepo(t)
			tc.setup(repo)

			_, err := newService(repo, nil).Delete(context.Background(), courseID)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCoursesService_Enroll(t *testing.T) {
	courseID := uuid.NewString()
	studentID := uuid.NewString()
	now := time.Now()

	t.Run("publishes enrolment event", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		pr := mocks.NewMockProducer(t)

		repo.EXPECT().EnrollUser(mock.Anything, courseID, studentID).
			Return(domain.Enrollment{CourseID: courseID, StudentID: studentID, EnrolledAt: now}, nil)
		pr.EXPECT().PublishUserEnrolled(events.UserEnrolled{CourseID: courseID, UserID: studentID}).
			Return(nil)

		got, err := newService(repo, pr).Enroll(context.Background(), courseID, studentID)
		require.NoError(t, err)
		assert.Equal(t, courseID, got.CourseID)
		assert.Equal(t, studentID, got.StudentID)
	})

	t.Run("broker failure does not fail the enrolment", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		pr := mocks.NewMockProducer(t)

		repo.EXPECT().EnrollUser(mock.Anything, courseID, studentID).
			Return(domain.Enrollment{CourseID: courseID, StudentID: studentID}, nil)
		pr.EXPECT().PublishUserEnrolled(mock.Anything).
			Return(errors.New("kafka is down"))

		_, err := newService(repo, pr).Enroll(context.Background(), courseID, studentID)
		require.NoError(t, err)
	})

	t.Run("repository error is propagated", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().EnrollUser(mock.Anything, courseID, studentID).
			Return(domain.Enrollment{}, errors.New("constraint"))

		_, err := newService(repo, nil).Enroll(context.Background(), courseID, studentID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to enroll user")
	})
}

func TestCoursesService_Expel(t *testing.T) {
	courseID := uuid.NewString()
	studentID := uuid.NewString()

	t.Run("publishes expulsion event", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		pr := mocks.NewMockProducer(t)

		repo.EXPECT().ExpelUser(mock.Anything, courseID, studentID).
			Return(domain.Enrollment{CourseID: courseID, StudentID: studentID}, nil)
		pr.EXPECT().PublishUserExpelled(events.UserExpelled{CourseID: courseID, UserID: studentID}).
			Return(nil)

		_, err := newService(repo, pr).Expel(context.Background(), courseID, studentID)
		require.NoError(t, err)
	})

	t.Run("missing enrolment is not found", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().ExpelUser(mock.Anything, courseID, studentID).
			Return(domain.Enrollment{}, domain.ErrNotFound)

		_, err := newService(repo, nil).Expel(context.Background(), courseID, studentID)
		assert.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestCoursesService_IsTeacher(t *testing.T) {
	courseID := uuid.NewString()
	userID := uuid.NewString()

	repo := mocks.NewMockCourseRepo(t)
	repo.EXPECT().IsTeacher(mock.Anything, courseID, userID).Return(true, nil)

	got, err := newService(repo, nil).IsTeacher(context.Background(), courseID, userID)
	require.NoError(t, err)
	assert.True(t, got)
}

func TestCoursesService_IsMember(t *testing.T) {
	courseID := uuid.NewString()
	userID := uuid.NewString()

	t.Run("member needs no teacher lookup", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().IsMember(mock.Anything, courseID, userID).Return(true, nil)

		got, err := newService(repo, nil).IsMember(context.Background(), courseID, userID)
		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("teacher counts as member", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().IsMember(mock.Anything, courseID, userID).Return(false, nil)
		repo.EXPECT().IsTeacher(mock.Anything, courseID, userID).Return(true, nil)

		got, err := newService(repo, nil).IsMember(context.Background(), courseID, userID)
		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("stranger is not a member", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().IsMember(mock.Anything, courseID, userID).Return(false, nil)
		repo.EXPECT().IsTeacher(mock.Anything, courseID, userID).Return(false, nil)

		got, err := newService(repo, nil).IsMember(context.Background(), courseID, userID)
		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("membership check failure is classified", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().IsMember(mock.Anything, courseID, userID).Return(false, errors.New("db is down"))

		_, err := newService(repo, nil).IsMember(context.Background(), courseID, userID)
		assert.ErrorIs(t, err, domain.ErrCheckMember)
	})

	t.Run("teacher check failure is classified", func(t *testing.T) {
		repo := mocks.NewMockCourseRepo(t)
		repo.EXPECT().IsMember(mock.Anything, courseID, userID).Return(false, nil)
		repo.EXPECT().IsTeacher(mock.Anything, courseID, userID).Return(false, errors.New("db is down"))

		_, err := newService(repo, nil).IsMember(context.Background(), courseID, userID)
		assert.ErrorIs(t, err, domain.ErrCheckTeacher)
	})
}

func TestCoursesService_ListForUser(t *testing.T) {
	userID := uuid.NewString()
	older := time.Now().Add(-time.Hour)
	newer := time.Now()

	repo := mocks.NewMockCourseRepo(t)
	repo.EXPECT().ListByTeacherID(mock.Anything, userID).
		Return([]domain.Course{{ID: "own", CreatedAt: older}}, nil)
	repo.EXPECT().ListByStudentID(mock.Anything, userID).
		Return([]domain.Course{{ID: "enrolled", CreatedAt: newer}}, nil)

	courses, err := newService(repo, nil).ListForUser(context.Background(), userID)
	require.NoError(t, err)
	require.Len(t, courses, 2)
	assert.Equal(t, "enrolled", courses[0].ID, "newest course must come first")
	assert.Equal(t, "own", courses[1].ID)
}

func TestCoursesService_ListStudents(t *testing.T) {
	courseID := uuid.NewString()

	repo := mocks.NewMockCourseRepo(t)
	repo.EXPECT().ListCourseStudents(mock.Anything, courseID, int32(0), int32(20)).
		Return([]domain.Student{{UserID: "s-1"}}, int32(1), nil)

	students, total, err := newService(repo, nil).ListStudents(context.Background(), courseID, 0, 20)
	require.NoError(t, err)
	assert.Len(t, students, 1)
	assert.Equal(t, int32(1), total)
}
