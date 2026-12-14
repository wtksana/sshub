package transfer_test

import (
	"context"
	"path/filepath"
	"testing"

	"sshub/internal/transfer"
)

func TestCancellationAfterPublishKeepsSuccess(t *testing.T) {
	s, c := fixture(t)
	src := filepath.Join(t.TempDir(), "done.txt")
	write(t, src, "published")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	files, err := c.OpenFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	progress, err := transfer.Run(ctx, files.Client, transfer.Request{
		Upload: true, Source: src, Destination: "/done.txt",
		Progress: func(p transfer.Progress) {
			if p.Files == 1 {
				cancel()
			}
		},
	})
	if err != nil || progress.Files != 1 || ctx.Err() == nil {
		t.Fatalf("publish result: %+v, %v", progress, err)
	}
	check(t, filepath.Join(s.Root, "done.txt"), "published")
}
