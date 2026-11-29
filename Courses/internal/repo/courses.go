package repo

import (
	"Classroom/Courses/internal/domain"
	"Classroom/Courses/internal/dto"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type courseRepo struct {
	storage *sqlx.DB
	qb      sq.StatementBuilderType
}

func NewCoursesRepo(db *sqlx.DB) *courseRepo {
	qb := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	return &courseRepo{
		storage: db,
		qb:      qb,
	}
}

func (r *courseRepo) Create(ctx context.Context, dto dto.CreateCourseDTO) (domain.Course, error) {
	m := make(map[string]any)
	m["teacher_id"] = dto.TeacherID
	m["title"] = dto.Title
	m["description"] = dto.Description
	if dto.Visibility != nil {
		m["visibility"] = *dto.Visibility
	}
	if dto.Public != nil {
		m["public"] = *dto.Public
	}

	if dto.StartTime != nil {
		m["start_time"] = *dto.StartTime
	}
	if dto.EndTime != nil {
		m["end_time"] = *dto.EndTime
	}

	query, args := r.qb.
		Insert("courses").
		SetMap(m).
		Suffix("RETURNING *").
		MustSql()

	var course Course
	err := r.storage.GetContext(ctx, &course, query, args...)
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to create course: %w", err)
	}

	return course.ToDomain(), nil
}

func (r *courseRepo) Delete(ctx context.Context, courseID string) (domain.Course, error) {
	query, args := r.qb.
		Delete("courses").
		Where(sq.Eq{"course_id": courseID}).
		Suffix("RETURNING *").
		MustSql()

	var course Course
	err := r.storage.GetContext(ctx, &course, query, args...)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.Course{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to delete course: %w", err)
	}

	return course.ToDomain(), nil
}

func (r *courseRepo) GetByID(ctx context.Context, courseID string) (domain.Course, error) {
	query, args := r.qb.
		Select("*").
		From("courses").
		Where(sq.Eq{"course_id": courseID}).
		MustSql()

	var course Course
	err := r.storage.GetContext(ctx, &course, query, args...)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.Course{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to get course: %v", err)
	}

	return course.ToDomain(), nil
}

func (r *courseRepo) ListByStudentID(ctx context.Context, studentID string) ([]domain.Course, error) {
	query, args := r.qb.
		Select("c.course_id", "c.teacher_id", "c.title", "c.description", "c.visibility", "c.public", "c.start_time", "c.end_time", "c.created_at").
		From("enrollments e").
		Join("courses c ON e.course_id = c.course_id").
		Where(sq.Eq{"e.student_id": studentID, "c.visibility": true}).
		Where(sq.Expr("c.teacher_id <> e.student_id")).
		OrderBy("c.created_at DESC").
		MustSql()

	var courses []Course
	err := r.storage.SelectContext(ctx, &courses, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return []domain.Course{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get courses: %v", err)
	}

	res := make([]domain.Course, len(courses))
	for i, c := range courses {
		res[i] = c.ToDomain()
	}
	return res, nil
}

func (r *courseRepo) ListByTeacherID(ctx context.Context, teacherID string) ([]domain.Course, error) {
	query, args := r.qb.
		Select("course_id", "teacher_id", "title", "description", "visibility", "public", "start_time", "end_time", "created_at").
		From("courses").
		Where(sq.Eq{"teacher_id": teacherID}).
		OrderBy("created_at DESC").
		MustSql()

	var courses []Course
	err := r.storage.SelectContext(ctx, &courses, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return []domain.Course{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get courses: %v", err)
	}

	res := make([]domain.Course, len(courses))
	for i, c := range courses {
		res[i] = c.ToDomain()
	}
	return res, nil
}

func (r *courseRepo) Update(ctx context.Context, dto dto.UpdateCourseDTO) (domain.Course, error) {
	m := make(map[string]any)
	if dto.Visibility != nil {
		m["visibility"] = *dto.Visibility
	}
	if dto.Public != nil {
		m["public"] = *dto.Public
	}
	if dto.Title != nil {
		m["title"] = *dto.Title
	}
	if dto.Description != nil {
		m["description"] = *dto.Description
	}
	if dto.StartTime != nil {
		m["start_time"] = *dto.StartTime
	}
	if dto.EndTime != nil {
		m["end_time"] = *dto.EndTime
	}
	query, args := r.qb.
		Update("courses").
		SetMap(m).
		Where(sq.Eq{"course_id": dto.ID}).
		Suffix("RETURNING *").
		MustSql()

	var course Course
	err := r.storage.GetContext(ctx, &course, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Course{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Course{}, fmt.Errorf("failed to update course: %v", err)
	}

	return course.ToDomain(), nil
}

// TODO fix return on conflict
func (r *courseRepo) EnrollUser(ctx context.Context, courseID, studentID string) (domain.Enrollment, error) {
	query, args := r.qb.
		Insert("enrollments").
		Columns("course_id", "student_id").
		Values(courseID, studentID).
		Suffix("ON CONFLICT DO NOTHING RETURNING *").
		MustSql()

	var enrollment Enrollment
	err := r.storage.GetContext(ctx, &enrollment, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		query, args = r.qb.
			Select("*").
			From("enrollments").
			Where(sq.Eq{"course_id": courseID, "student_id": studentID}).
			MustSql()
		err = r.storage.GetContext(ctx, &enrollment, query, args...)
	}
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to enroll user: %v", err)
	}
	return enrollment.ToDomain(), nil
}

func (r *courseRepo) ExpelUser(ctx context.Context, courseID, studentID string) (domain.Enrollment, error) {
	query, args := r.qb.
		Delete("enrollments").
		Where(sq.Eq{"course_id": courseID, "student_id": studentID}).
		Suffix("RETURNING *").
		MustSql()

	var enrollment Enrollment
	err := r.storage.GetContext(ctx, &enrollment, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Enrollment{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to expel user: %v", err)
	}

	return enrollment.ToDomain(), nil
}

func (r *courseRepo) IsTeacher(ctx context.Context, courseID, teacherID string) (bool, error) {
	query, args := r.qb.
		Select("TRUE").
		From("courses").
		Where(sq.Eq{"teacher_id": teacherID, "course_id": courseID}).
		MustSql()

	var isTeacher bool
	err := r.storage.GetContext(ctx, &isTeacher, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to verify teacher: %v", err)
	}

	return isTeacher, nil
}

func (r *courseRepo) IsMember(ctx context.Context, courseID, userID string) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM courses WHERE course_id = $1 AND teacher_id = $2
		UNION ALL
		SELECT 1 FROM enrollments e JOIN courses c ON c.course_id = e.course_id
		WHERE e.course_id = $1 AND e.student_id = $2 AND c.visibility
	)`
	args := []any{courseID, userID}

	var isMember bool
	err := r.storage.GetContext(ctx, &isMember, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to verify member: %v", err)
	}

	return isMember, nil
}

func (r *courseRepo) ListCourseStudents(ctx context.Context, courseID string, index, limit int32) ([]domain.Student, int32, error) {
	query, args := r.qb.
		Select("u.user_id", "u.email", "u.first_name", "u.last_name").
		From("enrollments e").
		Join("users u ON u.user_id = e.student_id").
		Where(sq.Eq{"e.course_id": courseID}).
		Limit(uint64(limit)).
		Offset(uint64(index * limit)).
		MustSql()

	var members []Student
	err := r.storage.SelectContext(ctx, &members, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return []domain.Student{}, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list course students: %v", err)
	}

	res := make([]domain.Student, len(members))
	for i, m := range members {
		res[i] = m.ToDomain()
	}

	countQuery, countArgs := r.qb.
		Select("COUNT(*)").
		From("enrollments").
		Where(sq.Eq{"course_id": courseID}).
		MustSql()

	var total int32
	err = r.storage.GetContext(ctx, &total, countQuery, countArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count course students: %v", err)
	}

	return res, total, nil
}

func (r *courseRepo) CreateInvite(ctx context.Context, p domain.CreateInviteParams) error {
	query, args := r.qb.
		Insert("course_invites").
		Columns("code", "course_id", "created_by", "expires_at", "max_uses").
		Values(p.Code, p.CourseID, p.CreatedBy, p.ExpiresAt, p.MaxUses).
		MustSql()

	if _, err := r.storage.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to create invite: %v", err)
	}
	return nil
}

func (r *courseRepo) RevokeInvite(ctx context.Context, courseID, code string) error {
	query, args := r.qb.
		Delete("course_invites").
		Where(sq.Eq{"course_id": courseID, "code": code}).
		MustSql()

	res, err := r.storage.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to revoke invite: %v", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// JoinByCode атомарно проверяет код, записывает пользователя и увеличивает счётчик использований.
func (r *courseRepo) JoinByCode(ctx context.Context, code, userID string) (domain.Enrollment, error) {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to begin tx: %v", err)
	}
	defer tx.Rollback()

	var invite struct {
		CourseID  string        `db:"course_id"`
		ExpiresAt sql.NullTime  `db:"expires_at"`
		MaxUses   sql.NullInt32 `db:"max_uses"`
		Uses      int32         `db:"uses"`
	}
	err = tx.GetContext(ctx, &invite,
		"SELECT course_id, expires_at, max_uses, uses FROM course_invites WHERE code = $1 FOR UPDATE", code)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Enrollment{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to get invite: %v", err)
	}

	if (invite.ExpiresAt.Valid && invite.ExpiresAt.Time.Before(time.Now())) ||
		(invite.MaxUses.Valid && invite.Uses >= invite.MaxUses.Int32) {
		return domain.Enrollment{}, domain.ErrInviteExpired
	}

	var member bool
	err = tx.GetContext(ctx, &member, `SELECT EXISTS (
		SELECT 1 FROM courses WHERE course_id = $1 AND teacher_id = $2
		UNION ALL
		SELECT 1 FROM enrollments WHERE course_id = $1 AND student_id = $2
	)`, invite.CourseID, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to check member: %v", err)
	}
	if member {
		return domain.Enrollment{}, domain.ErrAlreadyMember
	}

	var enrollment Enrollment
	err = tx.GetContext(ctx, &enrollment,
		"INSERT INTO enrollments (course_id, student_id) VALUES ($1, $2) RETURNING *", invite.CourseID, userID)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to enroll user: %v", err)
	}

	if _, err = tx.ExecContext(ctx, "UPDATE course_invites SET uses = uses + 1 WHERE code = $1", code); err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to update invite: %v", err)
	}

	if err = tx.Commit(); err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to commit: %v", err)
	}
	return enrollment.ToDomain(), nil
}

// HaveSharedCourse сообщает, состоят ли оба пользователя хотя бы в одном общем курсе.
func (r *courseRepo) HaveSharedCourse(ctx context.Context, userA, userB string) (bool, error) {
	query := `WITH a AS (
			SELECT course_id FROM courses WHERE teacher_id = $1
			UNION SELECT course_id FROM enrollments WHERE student_id = $1
		), b AS (
			SELECT course_id FROM courses WHERE teacher_id = $2
			UNION SELECT course_id FROM enrollments WHERE student_id = $2
		)
		SELECT EXISTS (SELECT 1 FROM a JOIN b USING (course_id))`

	var shared bool
	if err := r.storage.GetContext(ctx, &shared, query, userA, userB); err != nil {
		return false, fmt.Errorf("failed to check shared course: %v", err)
	}
	return shared, nil
}

// ListPublic возвращает публичные видимые курсы с флагом участия пользователя и общим числом.
func (r *courseRepo) ListPublic(ctx context.Context, userID string, q *string, index, limit int32) ([]domain.PublicCourse, int32, error) {
	where := "c.public AND c.visibility"
	args := []any{userID}
	if q != nil && *q != "" {
		args = append(args, "%"+escapeLike(*q)+"%")
		where += fmt.Sprintf(" AND c.title ILIKE $%d ESCAPE '\\'", len(args))
	}

	countWhere := "c.public AND c.visibility"
	var countArgs []any
	if q != nil && *q != "" {
		countArgs = append(countArgs, args[1])
		countWhere += " AND c.title ILIKE $1 ESCAPE '\\'"
	}
	var total int32
	if err := r.storage.GetContext(ctx, &total, "SELECT COUNT(*) FROM courses c WHERE "+countWhere, countArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to count public courses: %v", err)
	}
	args = append(args, limit, index*limit)
	query := fmt.Sprintf(`SELECT c.course_id, c.teacher_id, c.title, c.description, c.visibility, c.public,
			c.start_time, c.end_time, c.created_at,
			(c.teacher_id = $1 OR EXISTS (SELECT 1 FROM enrollments e WHERE e.course_id = c.course_id AND e.student_id = $1)) AS is_member
		FROM courses c WHERE %s ORDER BY c.created_at DESC LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args))

	var rows []struct {
		Course
		IsMember bool `db:"is_member"`
	}
	if err := r.storage.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, 0, fmt.Errorf("failed to list public courses: %v", err)
	}

	res := make([]domain.PublicCourse, len(rows))
	for i, row := range rows {
		res[i] = domain.PublicCourse{Course: row.Course.ToDomain(), IsMember: row.IsMember}
	}
	return res, total, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// JoinPublic записывает пользователя в публичный видимый курс.
func (r *courseRepo) JoinPublic(ctx context.Context, courseID, userID string) (domain.Enrollment, error) {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to begin tx: %v", err)
	}
	defer tx.Rollback()

	var teacherID string
	err = tx.GetContext(ctx, &teacherID,
		"SELECT teacher_id FROM courses WHERE course_id = $1 AND public AND visibility", courseID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Enrollment{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to get course: %v", err)
	}
	if teacherID == userID {
		return domain.Enrollment{}, domain.ErrAlreadyMember
	}

	var enrollment Enrollment
	err = tx.GetContext(ctx, &enrollment,
		"INSERT INTO enrollments (course_id, student_id) VALUES ($1, $2) ON CONFLICT DO NOTHING RETURNING *", courseID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Enrollment{}, domain.ErrAlreadyMember
	}
	if err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to enroll user: %v", err)
	}

	if err = tx.Commit(); err != nil {
		return domain.Enrollment{}, fmt.Errorf("failed to commit: %v", err)
	}
	return enrollment.ToDomain(), nil
}
