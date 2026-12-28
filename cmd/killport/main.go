package main

import (
	"os"

	"github.com/Ricrdoss/KillPort/internal/app"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	os.Exit(app.Run(version, commit, date))
}
