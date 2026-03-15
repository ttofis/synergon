package main

import (
	"fmt"
	"os"

	"github.com/urfave/cli/v2"
)

func main() {
	app := &cli.App{
		Name:    "launcher",
		Usage:   "CLI for the Launcher container management API",
		Version: "0.1.0",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "host",
				Aliases: []string{"H"},
				Usage:   "API host (overrides stored config)",
				EnvVars: []string{"LAUNCHER_HOST"},
			},
			&cli.StringFlag{
				Name:    "token",
				Aliases: []string{"t"},
				Usage:   "API token (overrides stored config)",
				EnvVars: []string{"LAUNCHER_API_TOKEN"},
			},
		},
		Commands: []*cli.Command{
			authCommand(),
			statusCommand(),
			containersCommand(),
			imagesCommand(),
			registriesCommand(),
			environmentsCommand(),
			secretsCommand(),
			logsCommand(),
			actionsCommand(),
		},
	}

	if err := app.Run(os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
