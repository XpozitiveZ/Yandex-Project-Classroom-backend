package tasks

import (
	"time"

	pb "Classroom/Gateway/pkg/api/tasks"
)

type LabConfig struct {
	Template string `json:"template" validate:"required" enums:"virtual-machines" example:"virtual-machines"`
	// Базовый образ из каталога GET /api/tasks/lab/templates.
	Image string `json:"image" validate:"required" example:"ubuntu-24.04.img"`
	// Профиль isolated разрешает связь worker и checker. Профиль nat добавляет исходящий доступ IPv4.
	Network string `json:"network" enums:"isolated,nat" default:"isolated"`
	// До 50 имён APT-пакетов для установки при подготовке контрольной точки.
	Packages []string `json:"packages,omitempty" maxItems:"50" example:"curl,make"`
	// Содержимое setup.sh в UTF-8, до 64 КиБ. В ответе доступно преподавателю.
	SetupScript string `json:"setup_script,omitempty" maxLength:"65536"`
	// Содержимое check.py в UTF-8, до 64 КиБ. При создании lab обязательно. В ответе доступно преподавателю.
	CheckScript string `json:"check_script,omitempty" minLength:"1" maxLength:"65536"`
	// Имя дополнительного образа для worker из того же каталога образов.
	WorkerImage string `json:"worker_image,omitempty"`
	// Лимит времени попытки в секундах. При превышении возвращается TL.
	TimeoutSeconds *int32 `json:"timeout_seconds,omitempty" format:"int32" minimum:"1" default:"900"`
} // @name LabConfig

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
	CheckpointVersion int32 `json:"checkpoint_version" validate:"required" minimum:"1" example:"1"`
	MaxScore          int32 `json:"max_score" validate:"required" minimum:"1" example:"20"`
	// Состояние подготовки текущей версии. Состояние ready разрешает сдачу, error означает ошибку подготовки.
	ProvisioningStatus string `json:"provisioning_status" validate:"required" enums:"not_prepared,preparing,worker_ready,checker_ready,ready,error" example:"ready"`
	// Сообщение диагностики для преподавателя, если доступно.
	Message string `json:"provisioning_message,omitempty"`
	// Этап подготовки, доступный преподавателю при ошибке.
	Stage string `json:"provisioning_stage,omitempty"`
	// Код причины сбоя подготовки для преподавателя.
	Reason string `json:"provisioning_reason,omitempty"`
} // @name LabDetails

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
	ID     string   `json:"id" validate:"required" example:"virtual-machines"`
	Title  string   `json:"title" validate:"required" example:"Virtual Machines"`
	Images []string `json:"images" validate:"required" example:"ubuntu-24.04.img"`
} // @name LabTemplate

type LabTemplatesResponse struct {
	Templates []LabTemplate `json:"templates" validate:"required"`
} // @name LabTemplatesResponse

type ResetLabCheckpointResponse struct {
	CheckpointVersion  int32  `json:"checkpoint_version" validate:"required" minimum:"1" example:"2"`
	ProvisioningStatus string `json:"provisioning_status" validate:"required" enums:"not_prepared" example:"not_prepared"`
} // @name ResetLabCheckpointResponse

type SubmitLabRequest struct {
	TaskID string `json:"task_id" validate:"required" format:"uuid" example:"5a430d16-851d-45a9-b55b-15838785adea"`
	// HTTPS URL публичного репозитория GitHub.
	RepositoryURL string `json:"repository_url" validate:"required" format:"uri" maxLength:"2048" example:"https://github.com/student/solution"`
	// SHA коммита из 40 шестнадцатеричных символов. При пустом значении Runner использует HEAD.
	Revision string `json:"revision" maxLength:"40"`
	// Содержимое файла .env в UTF-8, до 16 КиБ.
	EnvFile string `json:"env_file" maxLength:"16384"`
} // @name SubmitLabRequest

type LabAttempt struct {
	ID        string `json:"attempt_id" validate:"required" format:"uuid"`
	TaskID    string `json:"task_id" validate:"required" format:"uuid"`
	StudentID string `json:"student_id" validate:"required" format:"uuid"`
	// Версия стенда, закреплённая за попыткой.
	CheckpointVersion int32  `json:"checkpoint_version" validate:"required" minimum:"1" example:"1"`
	RepositoryURL     string `json:"repository_url" validate:"required" format:"uri" example:"https://github.com/student/solution"`
	// SHA в нижнем регистре. При проверке HEAD появляется после определения коммита.
	Revision string `json:"revision,omitempty" minLength:"40" maxLength:"40"`
	Status   string `json:"status" validate:"required" enums:"queued,running,passed,failed,error" example:"queued"`
	// Фаза выполнения. Номер и количество тестов появляются после первого события о тесте.
	Phase      string `json:"phase,omitempty" enums:"loading,starting,checking"`
	TestNumber *int32 `json:"test_number,omitempty" minimum:"1"`
	TestTotal  *int32 `json:"test_total,omitempty" minimum:"1"`
	// Итоговый код. OK означает завершённую проверку, RE ошибку выполнения, TL превышение лимита времени.
	Verdict string `json:"verdict,omitempty" enums:"OK,RE,TL"`
	Reason  string `json:"reason,omitempty"`
	// Диагностика, доступная преподавателю, если получена от Runner.
	Message string `json:"message,omitempty"`
	// Балл проверяющего скрипта. Итоговый балл задания доступен в списке заданий или статусов студентов.
	Score       *int32    `json:"score,omitempty" minimum:"0"`
	MaxScore    *int32    `json:"max_score,omitempty" minimum:"1"`
	SubmittedAt time.Time `json:"submitted_at" validate:"required" format:"date-time"`
} // @name LabAttempt

func NewLabAttempt(a *pb.LabAttempt) LabAttempt {
	return LabAttempt{
		ID: a.AttemptId, TaskID: a.TaskId, StudentID: a.StudentId, CheckpointVersion: a.CheckpointVersion,
		RepositoryURL: a.RepositoryUrl, Revision: a.Revision, Status: a.Status, Phase: a.Phase,
		TestNumber: a.TestNumber, TestTotal: a.TestTotal, Verdict: a.Verdict, Reason: a.Reason,
		Message: a.Message, Score: a.Score, MaxScore: a.MaxScore, SubmittedAt: a.SubmittedAt.AsTime(),
	}
}

type LabAttemptsResponse struct {
	Attempts []LabAttempt `json:"attempts" validate:"required"`
} // @name LabAttemptsResponse

type GradeTaskRequest struct {
	TaskID    string `json:"task_id" validate:"required" format:"uuid" example:"5a430d16-851d-45a9-b55b-15838785adea"`
	StudentID string `json:"student_id" validate:"required" format:"uuid" example:"21dad0c3-dcea-4c19-b501-fb2fe888f683"`
	Score     *int32 `json:"score" validate:"required" format:"int32" minimum:"0" example:"0"`
	Completed *bool  `json:"completed" validate:"required" example:"false"`
} // @name GradeTaskRequest
