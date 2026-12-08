package tasks

import (
	"time"

	pb "Classroom/Gateway/pkg/api/tasks"
)

type LabConfig struct {
	Template       string   `json:"template"`
	Image          string   `json:"image"`
	Network        string   `json:"network"`
	Packages       []string `json:"packages,omitempty"`
	SetupScript    string   `json:"setup_script,omitempty"`
	CheckScript    string   `json:"check_script,omitempty"`
	WorkerImage    string   `json:"worker_image,omitempty"`
	TimeoutSeconds *int32   `json:"timeout_seconds,omitempty"`
}

func (c *LabConfig) Proto() *pb.LabConfig {
	if c == nil {
		return nil
	}
	return &pb.LabConfig{
		Template: c.Template, Image: c.Image, Network: c.Network, Packages: c.Packages,
		SetupScript: c.SetupScript, CheckScript: c.CheckScript, WorkerImage: c.WorkerImage,
		TimeoutSeconds: c.TimeoutSeconds,
	}
}

type LabDetails struct {
	LabConfig
	CheckpointVersion  int32  `json:"checkpoint_version"`
	MaxScore           int32  `json:"max_score"`
	ProvisioningStatus string `json:"provisioning_status"`
	Message            string `json:"provisioning_message,omitempty"`
	Stage              string `json:"provisioning_stage,omitempty"`
	Reason             string `json:"provisioning_reason,omitempty"`
}

func NewLabDetails(lab *pb.LabDetails) LabDetails {
	c := lab.GetLab()
	return LabDetails{
		LabConfig: LabConfig{
			Template: c.Template, Image: c.Image, Network: c.Network, Packages: c.Packages,
			SetupScript: c.SetupScript, CheckScript: c.CheckScript, WorkerImage: c.WorkerImage,
			TimeoutSeconds: c.TimeoutSeconds,
		},
		CheckpointVersion: lab.CheckpointVersion, MaxScore: lab.MaxScore,
		ProvisioningStatus: lab.ProvisioningStatus, Message: lab.ProvisioningMessage,
		Stage: lab.ProvisioningStage, Reason: lab.ProvisioningReason,
	}
}

type LabTemplate struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Images []string `json:"images"`
}

type LabTemplatesResponse struct {
	Templates []LabTemplate `json:"templates"`
}

type ResetLabCheckpointResponse struct {
	CheckpointVersion  int32  `json:"checkpoint_version"`
	ProvisioningStatus string `json:"provisioning_status"`
}

type SubmitLabRequest struct {
	TaskID        string `json:"task_id"`
	RepositoryURL string `json:"repository_url"`
	Revision      string `json:"revision"`
	EnvFile       string `json:"env_file"`
}

type LabAttempt struct {
	ID                string    `json:"attempt_id"`
	TaskID            string    `json:"task_id"`
	StudentID         string    `json:"student_id"`
	CheckpointVersion int32     `json:"checkpoint_version"`
	RepositoryURL     string    `json:"repository_url"`
	Revision          string    `json:"revision,omitempty"`
	Status            string    `json:"status"`
	Phase             string    `json:"phase,omitempty"`
	TestNumber        *int32    `json:"test_number,omitempty"`
	TestTotal         *int32    `json:"test_total,omitempty"`
	Verdict           string    `json:"verdict,omitempty"`
	Reason            string    `json:"reason,omitempty"`
	Message           string    `json:"message,omitempty"`
	Score             *int32    `json:"score,omitempty"`
	MaxScore          *int32    `json:"max_score,omitempty"`
	SubmittedAt       time.Time `json:"submitted_at"`
}

func NewLabAttempt(a *pb.LabAttempt) LabAttempt {
	return LabAttempt{
		ID: a.AttemptId, TaskID: a.TaskId, StudentID: a.StudentId, CheckpointVersion: a.CheckpointVersion,
		RepositoryURL: a.RepositoryUrl, Revision: a.Revision, Status: a.Status, Phase: a.Phase,
		TestNumber: a.TestNumber, TestTotal: a.TestTotal, Verdict: a.Verdict, Reason: a.Reason,
		Message: a.Message, Score: a.Score, MaxScore: a.MaxScore, SubmittedAt: a.SubmittedAt.AsTime(),
	}
}

type LabAttemptsResponse struct {
	Attempts []LabAttempt `json:"attempts"`
}

type GradeTaskRequest struct {
	TaskID    string `json:"task_id"`
	StudentID string `json:"student_id"`
	Score     *int32 `json:"score"`
	Completed *bool  `json:"completed"`
}
