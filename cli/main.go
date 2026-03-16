package main

import (
	"fmt"
	"os"

	"github.com/urfave/cli/v2"
)

func main() {
	app := &cli.App{
		Name:    "ergon",
		Usage:   "CLI for the Ergon container orchestrator API",
		Version: "1.5.0",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "host",
				Aliases: []string{"H"},
				Usage:   "API host (overrides stored config)",
				EnvVars: []string{"ERGON_HOST"},
			},
			&cli.StringFlag{
				Name:    "token",
				Aliases: []string{"t"},
				Usage:   "API token (overrides stored config)",
				EnvVars: []string{"ERGON_API_TOKEN"},
			},
		},
		Commands: []*cli.Command{
			authCommand(),
			healthzCommand(),
			statusCommand(),
			containersCommand(),
			queueCommand(),
			deadLetterCommand(),
			imagesCommand(),
			registriesCommand(),
			environmentsCommand(),
			secretsCommand(),
			cronsCommand(),
			logsCommand(),
			actionsCommand(),
		},
	}

	if err := app.Run(os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
