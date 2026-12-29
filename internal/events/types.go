package events

// Event name constants
const (
	EventTaskProgress      = "TaskProgress"
	EventTaskStatusChanged = "TaskStatusChanged"
	EventTaskCompleted     = "TaskCompleted"
	EventTaskFailed        = "TaskFailed"
	EventLogMessage        = "LogMessage"
)

// TaskProgressData represents progress information for a task.
type TaskProgressData struct {
	TaskID    string  `json:"taskId"`
	ImageName string  `json:"imageName"`
	Step      string  `json:"step"`
	Progress  float64 `json:"progress"`
	Speed     int64   `json:"speed"`
	Message   string  `json:"message"`
}

// TaskStatusChangedData represents a task status change event.
type TaskStatusChangedData struct {
	TaskID    string `json:"taskId"`
	ImageName string `json:"imageName"`
	OldStatus string `json:"oldStatus"`
	NewStatus string `json:"newStatus"`
}

// TaskCompletedData represents a task completion event.
type TaskCompletedData struct {
	TaskID          string  `json:"taskId"`
	TotalImages     int     `json:"totalImages"`
	CompletedImages int     `json:"completedImages"`
	FailedImages    int     `json:"failedImages"`
	CancelledImages int     `json:"cancelledImages"`
	SkippedImages   int     `json:"skippedImages"`
	InventoryError  string  `json:"inventoryError,omitempty"`
	Duration        float64 `json:"duration"`
}

// TaskFailedData represents a task failure event.
type TaskFailedData struct {
	TaskID    string `json:"taskId"`
	ImageName string `json:"imageName"`
	Error     string `json:"error"`
}

// LogMessageData represents a log message event.
type LogMessageData struct {
	Level     string `json:"level"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}
