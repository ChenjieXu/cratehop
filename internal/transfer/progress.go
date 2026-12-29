package transfer

import (
	"time"

	"github.com/chenjiexu/cratehop/internal/models"
)

// CalculateOverallProgress computes the weighted overall progress across all tasks.
// Each task contributes equally (1/totalImages). Completed and skipped tasks count
// as 100%, failed tasks as 0%, and in-progress tasks use their current progress.
func CalculateOverallProgress(status *models.TaskStatus) float64 {
	if status.TotalImages == 0 {
		return 0
	}

	var total float64
	for _, task := range status.Tasks {
		switch task.Status {
		case models.TaskCompleted, models.TaskSkipped:
			total += 100
		case models.TaskFailed:
			total += 0
		default:
			total += task.Progress
		}
	}

	return total / float64(status.TotalImages)
}

// updateProgress runs under m.mu. Each event updates one contribution only.
func (m *Manager) updateProgress(task *models.ImageTask, progress float64, speed int64) {
	s := m.taskStatus
	s.OverallProgress += (progress - task.Progress) / float64(s.TotalImages)
	task.Progress, task.Speed = progress, speed
}

type speedMeter struct {
	last         time.Time
	bytes, speed int64
}

func (s *speedMeter) measure(n int64) int64 {
	now := time.Now()
	if elapsed := now.Sub(s.last).Seconds(); elapsed > 0 {
		instant := int64(float64(n-s.bytes) / elapsed)
		if s.bytes == 0 {
			s.speed = instant
		} else {
			s.speed = int64(0.7*float64(s.speed) + 0.3*float64(instant))
		}
	}
	s.last, s.bytes = now, n
	return s.speed
}
