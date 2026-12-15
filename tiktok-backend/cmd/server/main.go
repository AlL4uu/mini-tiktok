package main

import (
	"log"
	"mini-tiktok/config"
	"mini-tiktok/internal/app"
)

func main() {
	if err := config.Init("./config"); err != nil {
		log.Fatalf("Failed to init config: %v", err)
	}
	if err := app.Run(); err != nil {
		log.Fatalf("app exited: %v", err)
	}
}
