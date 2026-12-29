package events

// Emitter adapts the desktop event sink without linking Wails into the CLI.
type Emitter func(name string, data any)

// EmitTaskProgress emits a TaskProgress event.
func (e Emitter) EmitTaskProgress(data TaskProgressData) {
	e(EventTaskProgress, data)
}

// EmitTaskStatusChanged emits a TaskStatusChanged event.
func (e Emitter) EmitTaskStatusChanged(data TaskStatusChangedData) {
	e(EventTaskStatusChanged, data)
}

// EmitTaskCompleted emits a TaskCompleted event.
func (e Emitter) EmitTaskCompleted(data TaskCompletedData) {
	e(EventTaskCompleted, data)
}

// EmitTaskFailed emits a TaskFailed event.
func (e Emitter) EmitTaskFailed(data TaskFailedData) {
	e(EventTaskFailed, data)
}
