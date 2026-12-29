package service

import (
	"strings"
	"testing"

	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/transfer"
)

func TestRejectInvalidBatchesBeforeReadingCredentials(t *testing.T) {
	svc := NewTransferService(&transfer.Manager{}, nil)
	opts := models.TransferOptions{Concurrency: 1}
	good := models.ImageInfo{Name: "nginx", Tag: "latest"}
	tests := []struct {
		images []models.ImageInfo
		opts   models.TransferOptions
		match  string
	}{
		{nil, opts, "no images"},
		{[]models.ImageInfo{good, {Name: "bad image", Tag: "v1"}}, opts, "image 2"},
		{[]models.ImageInfo{{Name: "nginx:latest", Tag: ""}}, opts, "image 1"},
		{[]models.ImageInfo{good, {Name: "docker.io/library/nginx", Tag: "latest"}}, opts, "duplicate"},
		{[]models.ImageInfo{good}, models.TransferOptions{Concurrency: 11}, "concurrency"},
		{[]models.ImageInfo{good}, models.TransferOptions{Concurrency: 1, RemotePath: "./dir"}, "remote directory"},
		{[]models.ImageInfo{good}, models.TransferOptions{Concurrency: 1, Stream: true, Resume: true}, "archive"},
	}
	for _, tc := range tests {
		if _, err := svc.StartTransfer("test", tc.images, tc.opts); err == nil || !strings.Contains(err.Error(), tc.match) {
			t.Errorf("expected %q, got %v", tc.match, err)
		}
	}
}
