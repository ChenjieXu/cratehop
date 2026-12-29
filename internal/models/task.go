package models

import "time"

// TaskStatusType represents the status of a task or step.
type TaskStatusType string

const (
	TaskPending      TaskStatusType = "pending"
	TaskPulling      TaskStatusType = "pulling"
	TaskSaving       TaskStatusType = "saving"
	TaskTransferring TaskStatusType = "transferring"
	TaskLoading      TaskStatusType = "loading"
	TaskCompleted    TaskStatusType = "completed"
	TaskFailed       TaskStatusType = "failed"
	TaskCancelled    TaskStatusType = "cancelled"
	TaskSkipped      TaskStatusType = "skipped"
)

// ImageTask represents a single image transfer task.
type ImageTask struct {
	ID        string         `json:"id"`
	ImageName string         `json:"imageName"`
	ImageTag  string         `json:"imageTag"`
	Status    TaskStatusType `json:"status"`
	Progress  float64        `json:"progress"`
	Speed     int64          `json:"speed"`
	Error     string         `json:"error"`
	Steps     []StepStatus   `json:"steps"`
}

// StepStatus represents the status of an individual step within a task.
type StepStatus struct {
	Name     string         `json:"name"`
	Status   TaskStatusType `json:"status"`
	Progress float64        `json:"progress"`
	Message  string         `json:"message"`
}

// TaskStatus represents the overall status of a transfer operation.
type TaskStatus struct {
	ID              string      `json:"id"`
	TotalImages     int         `json:"totalImages"`
	CompletedImages int         `json:"completedImages"`
	FailedImages    int         `json:"failedImages"`
	CancelledImages int         `json:"cancelledImages"`
	SkippedImages   int         `json:"skippedImages"`
	OverallProgress float64     `json:"overallProgress"`
	Tasks           []ImageTask `json:"tasks"`
	StartTime       time.Time   `json:"startTime"`
	EndTime         time.Time   `json:"endTime"`
	IsRunning       bool        `json:"isRunning"`
}

// TransferOptions configures how images are transferred between hosts.
type TransferOptions struct {
	Stream           bool   `json:"stream"`
	Resume           bool   `json:"resume"`
	Compress         bool   `json:"compress"`
	CompressFormat   string `json:"compressFormat"`
	Concurrency      int    `json:"concurrency"`
	RemotePath       string `json:"remotePath"`
	CleanupAfterLoad bool   `json:"cleanupAfterLoad"`
	SkipExisting     bool   `json:"skipExisting"`
	RemoteDockerPath string `json:"remoteDockerPath"`
	UseSudo          bool   `json:"useSudo"`
}
