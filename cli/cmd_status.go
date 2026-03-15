package main

import "github.com/urfave/cli/v2"

func statusCommand() *cli.Command {
	return &cli.Command{
		Name:  "status",
		Usage: "Show server resource allocation status",
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Status()
			if err != nil {
				return err
			}
			printJSON(data)
			return nil
		},
	}
}
