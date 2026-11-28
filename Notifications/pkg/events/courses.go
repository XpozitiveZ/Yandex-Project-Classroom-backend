package events

type UserEnrolled struct {
	CourseID string `json:"course_id"`
	UserID   string `json:"user_id"`
}

type UserExpelled struct {
	CourseID string `json:"course_id"`
	UserID   string `json:"user_id"`
}
