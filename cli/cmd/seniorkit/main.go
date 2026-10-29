// Command seniorkit is the SeniorKit CLI: init, update, and audit for AI coding assistant setups.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/burhon97/senior-kit/cli/internal/command"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := command.NewRoot().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
