package repo

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"Classroom/Tasks/internal/domain"
	"Classroom/Tasks/internal/dto"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func TestLabQueuePostgres(t *testing.T) {
	storage := labTestDatabase(t)
	ctx := context.Background()
	const teacher = "10000000-0000-4000-8000-000000000001"
	const student = "10000000-0000-4000-8000-000000000002"
	const course = "10000000-0000-4000-8000-000000000003"
	const lesson = "10000000-0000-4000-8000-000000000004"
	_, err := storage.Exec(`
		INSERT INTO users (user_id, email, password_hash, first_name, last_name) VALUES
		  ('` + teacher + `', 'owner@example.test', '', 'A', 'B'),
		  ('` + student + `', 'student@example.test', '', 'C', 'D');
		INSERT INTO courses (course_id, teacher_id, title, description)
		  VALUES ('` + course + `', '` + teacher + `', 'Course', '');
		INSERT INTO lessons (lesson_id, course_id, title, content)
		  VALUES ('` + lesson + `', '` + course + `', 'Lesson', '');
		INSERT INTO enrollments (course_id, student_id) VALUES ('` + course + `', '` + student + `');`)
	requireLabDB(t, err)

	labs := NewLabRepo(storage)
	tasks := NewTaskRepo(storage)
	maximum := int32(20)
	task, err := tasks.Create(ctx, dto.CreateTaskDTO{
		Title: "Lab", Content: "Run an image", CourseID: course, LessonID: lesson,
		Type: domain.TaskLab, MaxScore: &maximum,
		Lab: &domain.LabConfig{Template: domain.VMTemplate, Image: "ubuntu.img", Network: "isolated", TimeoutSeconds: 30},
	})
	requireLabDB(t, err)
	submission := domain.LabSubmission{
		TaskID: task.ID, StudentID: student, RepositoryURL: "https://github.com/example/lab", EnvFile: "EXAMPLE=1",
	}
	if _, err := labs.Submit(ctx, submission); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("submit before ready: %v", err)
	}
	lab, err := labs.Get(ctx, task.ID)
	requireLabDB(t, err)
	if lab.Version != 1 || lab.ProvisioningStatus != "not_prepared" || lab.Config.Image != "ubuntu.img" {
		t.Fatalf("initial lab: %+v", lab)
	}
	claim := func(attemptID string, version int32) domain.LabLease {
		t.Helper()
		job, err := NewLabRepo(storage).Claim(ctx)
		requireLabDB(t, err)
		if job == nil || job.TaskID != task.ID || job.AttemptID != attemptID || job.Version != version {
			t.Fatalf("claim attempt=%q version=%d: %+v", attemptID, version, job)
		}
		return job.LabLease
	}
	prep := claim("", 1)
	requireLabDB(t, labs.Renew(ctx, prep))
	for _, status := range []string{"worker_ready", "checker_ready"} {
		requireLabDB(t, labs.Progress(ctx, prep, domain.LabProgress{ProvisioningStatus: status}))
		lab, err := labs.Get(ctx, task.ID)
		requireLabDB(t, err)
		if lab.ProvisioningStatus != status {
			t.Fatalf("preparation status: got %s, want %s", lab.ProvisioningStatus, status)
		}
	}
	requireLabDB(t, labs.Finish(ctx, prep, domain.LabResult{Verdict: "OK"}))

	attempt, err := labs.Submit(ctx, submission)
	requireLabDB(t, err)
	if _, err := labs.Submit(ctx, submission); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate submit: %v", err)
	}
	check := claim(attempt.ID, 1)
	requireLabDB(t, labs.Progress(ctx, check, domain.LabProgress{Phase: "checking", TestNumber: 1, TestTotal: 2}))
	history, err := labs.ListAttempts(ctx, task.ID, &submission.StudentID)
	requireLabDB(t, err)
	if len(history) != 1 || history[0].TestNumber == nil || *history[0].TestNumber != 1 || history[0].Phase != "checking" {
		t.Fatalf("progress: %+v", history)
	}
	version, err := labs.Reset(ctx, task.ID)
	requireLabDB(t, err)
	if version != 2 {
		t.Fatalf("new version: %d", version)
	}
	checkRetention := func(wantOld bool) {
		t.Helper()
		states, err := labs.CheckpointStates(ctx, []domain.LabCheckpointRef{
			{TaskID: task.ID, Version: 1}, {TaskID: task.ID, Version: 2},
			{TaskID: task.ID, Version: 99},
		})
		requireLabDB(t, err)
		keep := make(map[int32]bool)
		for _, state := range states {
			keep[state.Version] = state.Keep
		}
		old, found := keep[1]
		if len(keep) != 2 || !found || old != wantOld || !keep[2] {
			t.Fatalf("checkpoint retention = %+v, want v1=%t and v2=true", keep, wantOld)
		}
	}
	checkRetention(true)
	zero, scriptMax, scriptScore := int32(0), int32(10), int32(6)
	requireLabDB(t, labs.Finish(ctx, check, domain.LabResult{Verdict: "OK", Score: &zero, MaxScore: &scriptMax}))
	checkRetention(false)
	requireLabDB(t, labs.Finish(ctx, check, domain.LabResult{Verdict: "OK", Score: &scriptScore, MaxScore: &scriptMax}))
	if _, err := labs.Submit(ctx, submission); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("submit before replacement ready: %v", err)
	}
	checkGrade := func(wantScore int32, wantCompleted bool) {
		t.Helper()
		rows, err := tasks.ListByStudentID(ctx, student, course, nil)
		requireLabDB(t, err)
		if len(rows) != 1 || rows[0].Score == nil || *rows[0].Score != wantScore || rows[0].Completed != wantCompleted {
			t.Fatalf("student grade: %+v, want %d/%t", rows, wantScore, wantCompleted)
		}
	}
	checkGrade(0, true)
	requireLabDB(t, labs.Finish(ctx, claim("", 2), domain.LabResult{Verdict: "OK"}))
	attempt, err = labs.Submit(ctx, submission)
	requireLabDB(t, err)
	requireLabDB(t, labs.Finish(ctx, claim(attempt.ID, 2), domain.LabResult{Verdict: "OK", Score: &scriptScore, MaxScore: &scriptMax}))
	checkGrade(12, true)
	for _, result := range []domain.LabResult{{Verdict: "RE", Reason: "START_FAILED"}, {Verdict: "TL", Reason: "TIME_LIMIT"}} {
		attempt, err = labs.Submit(ctx, submission)
		requireLabDB(t, err)
		requireLabDB(t, labs.Finish(ctx, claim(attempt.ID, 2), result))
		checkGrade(12, true)
	}
	_, err = labs.Grade(ctx, domain.TaskStatus{TaskID: task.ID, UserID: student, Score: &zero, Completed: false})
	requireLabDB(t, err)
	attempt, err = labs.Submit(ctx, submission)
	requireLabDB(t, err)
	requireLabDB(t, labs.Finish(ctx, claim(attempt.ID, 2), domain.LabResult{Verdict: "OK", Score: &scriptScore, MaxScore: &scriptMax}))
	checkGrade(0, false)

	attempt, err = labs.Submit(ctx, submission)
	requireLabDB(t, err)
	stale := claim(attempt.ID, 2)
	_, err = storage.Exec(`UPDATE lab_jobs SET lease_until = NOW() - INTERVAL '1 second' WHERE job_id = $1`, stale.JobID)
	requireLabDB(t, err)
	requireLabDB(t, labs.Expire(ctx))
	if err := labs.Finish(ctx, stale, domain.LabResult{Verdict: "OK", Score: &scriptScore, MaxScore: &scriptMax}); !errors.Is(err, domain.ErrLeaseExpired) {
		t.Fatalf("expired runner finished a job: %v", err)
	}
	history, err = labs.ListAttempts(ctx, task.ID, &submission.StudentID)
	requireLabDB(t, err)
	if got := history[0]; got.ID != attempt.ID || got.Status != "error" || got.Verdict != "RE" || got.Reason != "INTERRUPTED" {
		t.Fatalf("expired attempt: %+v", got)
	}
	checkGrade(0, false)

	version, err = labs.Reset(ctx, task.ID)
	requireLabDB(t, err)
	requireLabDB(t, labs.Finish(ctx, claim("", version), domain.LabResult{
		Verdict: "RE", Stage: "setup", Reason: "SETUP_FAILED", Message: "setup exited with code 1",
	}))
	lab, err = labs.Get(ctx, task.ID)
	requireLabDB(t, err)
	if lab.ProvisioningStatus != "error" || lab.ProvisioningStage != "setup" || lab.ProvisioningReason != "SETUP_FAILED" {
		t.Fatalf("preparation failure: %+v", lab)
	}
	requireLabDB(t, tasks.Delete(ctx, task.ID))
	states, err := labs.CheckpointStates(ctx, []domain.LabCheckpointRef{{TaskID: task.ID, Version: version}})
	requireLabDB(t, err)
	if len(states) != 0 {
		t.Fatalf("deleted task still retains checkpoints: %+v", states)
	}
}

func requireLabDB(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func labTestDatabase(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("LAB_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LAB_TEST_DATABASE_URL to use a PostgreSQL test database")
	}
	root, err := sqlx.Connect("postgres", dsn)
	requireLabDB(t, err)
	t.Cleanup(func() { root.Close() })
	schema := "lab_test_" + strings.ReplaceAll(uuid.New().String(), "-", "")
	_, err = root.Exec(`CREATE SCHEMA "` + schema + `"`)
	requireLabDB(t, err)
	t.Cleanup(func() { _, _ = root.Exec(`DROP SCHEMA "` + schema + `" CASCADE`) })
	testDSN, err := url.Parse(dsn)
	requireLabDB(t, err)
	values := testDSN.Query()
	values.Set("search_path", schema)
	testDSN.RawQuery = values.Encode()
	testDB, err := sqlx.Connect("postgres", testDSN.String())
	requireLabDB(t, err)
	t.Cleanup(func() { testDB.Close() })
	migrations, err := filepath.Glob("../../../Common/Migrations/*.up.sql")
	requireLabDB(t, err)
	for _, migration := range migrations {
		data, err := os.ReadFile(migration)
		requireLabDB(t, err)
		_, err = testDB.Exec(string(data))
		requireLabDB(t, err)
	}
	return testDB
}
