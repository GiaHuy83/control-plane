package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"control-plane/internal/adapter/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := mcp.NewServer(mcp.Config{
		BaseURL:    os.Getenv("CONTROL_PLANE_URL"),
		AdminToken: os.Getenv("CONTROL_PLANE_ADMIN_TOKEN"),
		GuidePath:  os.Getenv("CONTROL_PLANE_GUIDE_PATH"),
	}, nil)

	log.SetOutput(os.Stderr)
	if err := srv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil && err != context.Canceled {
		log.Fatalf("control-plane mcp error: %v", err)
	}
}
