package domain

import "time"

const (
	TaskCheckbox = "checkbox"
	TaskLab      = "lab"
	VMTemplate   = "virtual-machines"
)

type LabConfig struct {
	Template       string   `json:"template"`
	Image          string   `json:"image"`
	Network        string   `json:"network"`
	Packages       []string `json:"packages"`
	SetupScript    string   `json:"setup_script"`
	CheckScript    string   `json:"check_script"`
	WorkerImage    string   `json:"worker_image"`
	TimeoutSeconds int32    `json:"timeout_seconds"`
}

type LabDetails struct {
	TaskID              string `db:"task_id"`
	Version             int32  `db:"version"`
	MaxScore            int32  `db:"max_score"`
	ProvisioningStatus  string `db:"provisioning_status"`
	ProvisioningMessage string `db:"provisioning_message"`
	ProvisioningStage   string `db:"provisioning_stage"`
	ProvisioningReason  string `db:"provisioning_reason"`
	Config              LabConfig
}

type LabSubmission struct {
	TaskID        string
	StudentID     string
	RepositoryURL string
	Revision      string
	EnvFile       string
}

type LabAttempt struct {
	ID                string    `db:"attempt_id"`
	TaskID            string    `db:"task_id"`
	StudentID         string    `db:"student_id"`
	CheckpointVersion int32     `db:"checkpoint_version"`
	RepositoryURL     string    `db:"repository_url"`
	Revision          string    `db:"revision"`
	Status            string    `db:"status"`
	Phase             string    `db:"phase"`
	TestNumber        *int32    `db:"test_number"`
	TestTotal         *int32    `db:"test_total"`
	Verdict           string    `db:"verdict"`
	Reason            string    `db:"reason"`
	Message           string    `db:"message"`
	Score             *int32    `db:"score"`
	MaxScore          *int32    `db:"max_score"`
	SubmittedAt       time.Time `db:"submitted_at"`
}

type LabLease struct {
	JobID string `db:"job_id"`
	Token string `db:"lease_token"`
}

type LabCheckpointRef struct {
	TaskID  string `db:"task_id" json:"task_id"`
	Version int32  `db:"version" json:"version"`
}

type LabCheckpointState struct {
	LabCheckpointRef
	Keep bool `db:"keep"`
}

type LabJob struct {
	LabLease
	TaskID        string `db:"task_id"`
	Version       int32  `db:"version"`
	AttemptID     string `db:"attempt_id"`
	RepositoryURL string `db:"repository_url"`
	Revision      string `db:"revision"`
	EnvFile       string `db:"env_file"`
	Config        LabConfig
}

type LabProgress struct {
	ProvisioningStatus string
	Phase              string
	TestNumber         int32
	TestTotal          int32
}

type LabResult struct {
	Verdict  string
	Stage    string
	Reason   string
	Message  string
	Revision string
	Score    *int32
	MaxScore *int32
}
