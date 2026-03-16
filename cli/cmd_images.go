package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func imagesCommand() *cli.Command {
	return &cli.Command{
		Name:    "images",
		Aliases: []string{"i"},
		Usage:   "Manage images and polls",
		Subcommands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List pulled images",
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListImages()
					if err != nil {
						return err
					}
					var resp struct {
						Images []struct {
							Image    string `json:"image"`
							Digest   string `json:"digest"`
							PulledAt string `json:"pulled_at"`
						} `json:"images"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					rows := make([][]string, len(resp.Images))
					for i, img := range resp.Images {
						rows[i] = []string{img.Image, truncate(img.Digest, 20), fmtTime(img.PulledAt)}
					}
					printTable([]string{"IMAGE", "DIGEST", "PULLED"}, rows)
					return nil
				},
			},
			{
				Name:      "pull",
				Usage:     "Pull an image",
				ArgsUsage: "<image>",
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required (e.g. alpine:latest)")
					}
					data, err := clientFromCtx(c).PullImage(image)
					if err != nil {
						return err
					}
					var resp struct {
						Image  string `json:"image"`
						Digest string `json:"digest"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printOK(fmt.Sprintf("Pulled %s (%s)", resp.Image, truncate(resp.Digest, 20)))
					return nil
				},
			},
			{
				Name:      "revert",
				Usage:     "Revert to previous image version",
				ArgsUsage: "<image>",
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required")
					}
					data, err := clientFromCtx(c).RevertImage(image)
					if err != nil {
						return err
					}
					var resp struct {
						Image  string `json:"image"`
						Digest string `json:"digest"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					printOK(fmt.Sprintf("Reverted %s (%s)", resp.Image, truncate(resp.Digest, 20)))
					return nil
				},
			},
			{
				Name:      "tags",
				Usage:     "List local tags for an image",
				ArgsUsage: "<image>",
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required")
					}
					data, err := clientFromCtx(c).ListImageTags(image)
					if err != nil {
						return err
					}
					var resp struct {
						Tags []string `json:"tags"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					for _, tag := range resp.Tags {
						fmt.Println(tag)
					}
					if len(resp.Tags) == 0 {
						fmt.Println("No tags found.")
					}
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
				Action: func(c *cli.Context) error {
					data, err := clientFromCtx(c).ListImagePolls()
					if err != nil {
						return err
					}
					var resp struct {
						Polls []struct {
							ID            int64  `json:"id"`
							Image         string `json:"image"`
							IntervalSec   int    `json:"interval_sec"`
							LastCheckedAt string `json:"last_checked_at"`
							CreatedAt     string `json:"created_at"`
						} `json:"polls"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					rows := make([][]string, len(resp.Polls))
					for i, p := range resp.Polls {
						rows[i] = []string{
							fmt.Sprintf("%d", p.ID),
							p.Image,
							fmt.Sprintf("%ds", p.IntervalSec),
							fmtTime(p.LastCheckedAt),
						}
					}
					printTable([]string{"ID", "IMAGE", "INTERVAL", "LAST CHECKED"}, rows)
					return nil
				},
			},
			{
				Name:      "create",
				Usage:     "Create a poll configuration",
				ArgsUsage: "<image>",
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "interval", Required: true, Usage: "Poll interval in seconds"},
				},
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required")
					}
					_, err := clientFromCtx(c).CreateImagePoll(image, c.Int("interval"))
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Created poll for %s (every %ds)", image, c.Int("interval")))
					return nil
				},
			},
			{
				Name:      "update",
				Usage:     "Update a poll interval",
				ArgsUsage: "<image>",
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "interval", Required: true, Usage: "New poll interval in seconds"},
				},
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required")
					}
					_, err := clientFromCtx(c).UpdateImagePoll(image, c.Int("interval"))
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Updated poll for %s (every %ds)", image, c.Int("interval")))
					return nil
				},
			},
			{
				Name:      "delete",
				Aliases:   []string{"rm"},
				Usage:     "Delete a poll configuration",
				ArgsUsage: "<image>",
				Action: func(c *cli.Context) error {
					image := c.Args().First()
					if image == "" {
						return fmt.Errorf("image name required")
					}
					_, err := clientFromCtx(c).DeleteImagePoll(image)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Deleted poll for %s", image))
					return nil
				},
			},
		},
	}
}
