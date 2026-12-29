package transfer

import (
	"context"
	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/logger"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

// EventEmitter defines the event operations needed by the transfer pipeline.
type EventEmitter interface {
	EmitTaskProgress(data events.TaskProgressData)
	EmitTaskStatusChanged(data events.TaskStatusChangedData)
	EmitTaskCompleted(data events.TaskCompletedData)
	EmitTaskFailed(data events.TaskFailedData)
}

// DockerManager defines the Docker operations needed by the transfer pipeline.
type DockerManager interface {
	PullImageContext(ctx context.Context, imageName string, onProgress func(current, total int64)) error
	SaveImageContext(ctx context.Context, imageName, outputPath string, compress bool, onProgress func(written int64)) error
	ImageExistsContext(ctx context.Context, imageName string) (bool, error)
}

// SSHClient defines the SSH operations needed by the transfer pipeline.
type SSHClient interface {
	UploadFile(localPath, remotePath string, onProgress func(transferred, total int64)) error
	Execute(cmd string) (string, error)
	ExecuteWithInput(cmd, stdin string) (string, error)
	Close() error
}

// SSHClientFactory creates a new SSH client from the given config.
type SSHClientFactory func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error)

// defaultSSHFactory is the production SSH client factory.
var defaultSSHFactory SSHClientFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
	return sshclient.NewClientContext(ctx, cfg, log)
}
