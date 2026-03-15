package main

import "github.com/urfave/cli/v2"

func imagesCommand() *cli.Command {
	return &cli.Command{
		Name:    "images",
		Aliases: []string{"i"},
		Usage:   "Manage images and polls",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List images available in an environment",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListImages(c.String("environment"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "pull",
				Usage: "Pull an image",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Image name (e.g. alpine:latest)"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).PullImage(c.String("image"), c.String("environment"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "revert",
				Usage: "Revert to previous image version",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Image name"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).RevertImage(c.String("image"), c.String("environment"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "tags",
				Usage: "List local tags for an image",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Image name"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListImageTags(c.String("image"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			pollsSubcommand(),
		},
	}
}

func pollsSubcommand() *cli.Command {
	return &cli.Command{
		Name:  "polls",
		Usage: "Manage image poll configurations",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List poll configurations",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Filter by environment"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListImagePolls(c.String("environment"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "create",
				Usage: "Create a poll configuration",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Image name"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
					&cli.IntFlag{Name: "interval", Required: true, Usage: "Poll interval in seconds"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).CreateImagePoll(c.String("image"), c.String("environment"), c.Int("interval"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:  "update",
				Usage: "Update a poll interval",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Image name"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
					&cli.IntFlag{Name: "interval", Required: true, Usage: "New poll interval in seconds"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).UpdateImagePoll(c.String("image"), c.String("environment"), c.Int("interval"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
			{
				Name:    "delete",
				Aliases: []string{"rm"},
				Usage:   "Delete a poll configuration",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "image", Aliases: []string{"i"}, Required: true, Usage: "Image name"},
					&cli.StringFlag{Name: "environment", Aliases: []string{"e"}, Usage: "Environment name"},
				},
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).DeleteImagePoll(c.String("image"), c.String("environment"))
					if err != nil {
						return err
					}
					printJSON(data)
					return nil
				},
			},
		},
	}
}
