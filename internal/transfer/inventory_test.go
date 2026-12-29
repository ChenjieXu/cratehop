package transfer

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

func TestSkipRequiresCompleteInventory(t *testing.T) {
	for _, tt := range []struct {
		name, output string
		err          error
	}{
		{"unavailable", "private diagnostic", errors.New("command failed")},
		{"partial", "alpine:latest\nprivate diagnostic\n", nil},
		{"untagged output", "nginx\n", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := &mockDockerManager{}
			c := &mockSSHClient{executeResult: tt.output, executeErr: tt.err}
			m := newTestManager(d)
			m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
			opts := defaultOptions()
			opts.SkipExisting = true
			images := []models.ImageInfo{{Name: "alpine", Tag: "latest"}, {Name: "nginx", Tag: "1"}}
			if _, err := m.StartTransfer(images, defaultSSHConfig(), opts); err != nil || !waitUntilDone(m, 2*time.Second) {
				t.Fatalf("inventory check did not settle: %v", err)
			}
			s := m.GetTaskStatus()
			if s.FailedImages != len(images) || s.SkippedImages != 0 || s.CompletedImages != 0 ||
				d.existsCalled != 0 || d.pullCalled != 0 || d.saveCalled != 0 || c.uploadCalled != 0 || c.executeCalled != 1 {
				t.Fatalf("failed %d, skipped %d, local checks %d, uploads %d, commands %d", s.FailedImages, s.SkippedImages, d.existsCalled, c.uploadCalled, c.executeCalled)
			}
			for _, task := range s.Tasks {
				if !strings.Contains(task.Error, "remote inventory unavailable") || strings.Contains(task.Error, "private") {
					t.Fatal("missing or unsafe inventory diagnostic")
				}
			}
		})
	}
}

func TestSkipMatchesNormalizedRemoteTags(t *testing.T) {
	d := &mockDockerManager{}
	c := &mockSSHClient{executeResult: "<none>:<none>\napp:<none>\r\ndocker.io/library/alpine:latest\nregistry.example.org:5000/team/api:v2\n"}
	m := newTestManager(d)
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
	opts := defaultOptions()
	opts.SkipExisting = true
	images := []models.ImageInfo{{Name: "alpine", Tag: "latest"}, {Name: "registry.example.org:5000/team/api", Tag: "v2"}}
	if _, err := m.StartTransfer(images, defaultSSHConfig(), opts); err != nil || !waitUntilDone(m, time.Second) {
		t.Fatal(err)
	}
	if m.GetTaskStatus().SkippedImages != 2 || d.existsCalled != 0 || c.executeCalled != 1 {
		t.Fatalf("expected two skips, got %d", m.GetTaskStatus().SkippedImages)
	}
}

func TestSkipAcceptsEmptyRemote(t *testing.T) {
	for _, output := range []string{"", "<none>:<none>\nteam/app:<none>\n"} {
		c := &mockSSHClient{executeResult: output}
		m := newTestManager(&mockDockerManager{})
		m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
		existing, err := m.inventory(context.Background(), defaultSSHConfig(), defaultOptions())
		if err != nil || len(existing) != 0 || c.executeCalled != 1 {
			t.Fatalf("expected empty inventory, got %v, %v", existing, err)
		}
	}
}

func TestInventoryFailureIsOneBatchEvent(t *testing.T) {
	m := newTestManager(&mockDockerManager{})
	c := &mockSSHClient{executeErr: errors.New("denied")}
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
	done := make(chan events.TaskCompletedData, 1)
	var perImage atomic.Int32
	m.emitter = events.Emitter(func(name string, data any) {
		if name == events.EventTaskCompleted {
			done <- data.(events.TaskCompletedData)
		} else {
			perImage.Add(1)
		}
	})
	opts := defaultOptions()
	opts.SkipExisting = true
	images := make([]models.ImageInfo, 10000)
	for i := range images {
		images[i] = models.ImageInfo{Name: "image", Tag: strconv.Itoa(i)}
	}
	if _, err := m.StartTransfer(images, defaultSSHConfig(), opts); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-done:
		if result.FailedImages != len(images) || perImage.Load() != 0 || result.InventoryError == "" {
			t.Fatalf("failed %d, individual events %d", result.FailedImages, perImage.Load())
		}
	case <-time.After(4 * time.Second):
		t.Fatal("missing batch event")
	}
	for _, task := range m.GetTaskStatus().Tasks {
		if task.Status != models.TaskFailed || task.Error == "" || task.Steps[0].Status != models.TaskPending {
			t.Fatal("batch check must leave individual pull steps untouched")
		}
	}
}
