package events

import (
	"context"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Emitter wraps the Wails runtime event system for emitting typed events.
type Emitter struct {
	ctx context.Context
}

// NewEmitter creates a new Emitter with the given context.
func NewEmitter(ctx context.Context) *Emitter {
	return &Emitter{ctx: ctx}
}

// SetContext updates the context used for emitting events.
func (e *Emitter) SetContext(ctx context.Context) {
	e.ctx = ctx
}

// Emit sends a generic event with the given name and data.
func (e *Emitter) Emit(eventName string, data interface{}) {
	wailsRuntime.EventsEmit(e.ctx, eventName, data)
}

// EmitTaskProgress emits a TaskProgress event.
func (e *Emitter) EmitTaskProgress(data TaskProgressData) {
	e.Emit(EventTaskProgress, data)
}

// EmitTaskStatusChanged emits a TaskStatusChanged event.
func (e *Emitter) EmitTaskStatusChanged(data TaskStatusChangedData) {
	e.Emit(EventTaskStatusChanged, data)
}

// EmitTaskCompleted emits a TaskCompleted event.
func (e *Emitter) EmitTaskCompleted(data TaskCompletedData) {
	e.Emit(EventTaskCompleted, data)
}

// EmitTaskFailed emits a TaskFailed event.
func (e *Emitter) EmitTaskFailed(data TaskFailedData) {
	e.Emit(EventTaskFailed, data)
}

// EmitLogMessage emits a LogMessage event.
func (e *Emitter) EmitLogMessage(data LogMessageData) {
	e.Emit(EventLogMessage, data)
}
