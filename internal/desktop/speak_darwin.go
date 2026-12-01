package desktop

import (
	"context"
	"os/exec"
)

func newSpeaker() func(context.Context, string) error {
	say, err := exec.LookPath("say")
	if err != nil {
		return nil
	}
	return func(ctx context.Context, text string) error {
		err := exec.CommandContext(ctx, say, "-v", "Samantha", "-r", "150", "--", text).Run()
		if err == nil || ctx.Err() != nil {
			return err
		}
		return exec.CommandContext(ctx, say, "--", text).Run()
	}
}
