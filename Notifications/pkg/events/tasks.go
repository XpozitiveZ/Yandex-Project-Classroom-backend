package events

type TaskCreated struct {
	CourseID string `json:"course_id"`
	TaskID   string `json:"task_id"`
}
