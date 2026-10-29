// Command seniorkit is the SeniorKit CLI: init, update, and audit for AI coding assistant setups.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/burhon97/senior-kit/cli/internal/command"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := command.NewRoot().ExecuteContext(ctx)
	stop()
	if err == nil {
		return
	}
	code := command.ExitFailure
	var ee *command.ExitError
	if errors.As(err, &ee) {
		code = ee.Code
	}
	if ee == nil || ee.Err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	os.Exit(code)
}
