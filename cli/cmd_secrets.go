package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v2"
)

func secretsCommand() *cli.Command {
	return &cli.Command{
		Name:    "secrets",
		Aliases: []string{"s"},
		Usage:   "Manage environment secrets",
		Subcommands: []*cli.Command{
			{
				Name:      "list",
				Aliases:   []string{"ls"},
				Usage:     "List secret keys in an environment",
				ArgsUsage: "<environment>",
				Action: func(c *cli.Context) error {
					name := c.Args().First()
					if name == "" {
						return fmt.Errorf("environment name required")
					}
					data, err := clientFromCtx(c).ListSecrets(name)
					if err != nil {
						return err
					}
					var resp struct {
						Keys []string `json:"keys"`
					}
					if err := mustUnmarshal(data, &resp); err != nil {
						return err
					}
					if len(resp.Keys) == 0 {
						fmt.Println("No secrets configured.")
						return nil
					}
					for _, k := range resp.Keys {
						fmt.Println(k)
					}
					return nil
				},
			},
			{
				Name:      "set",
				Usage:     "Set a secret in an environment",
				ArgsUsage: "<environment> <key> <value>",
				Action: func(c *cli.Context) error {
					if c.NArg() < 3 {
						return fmt.Errorf("usage: secrets set <environment> <key> <value>")
					}
					env := c.Args().Get(0)
					key := c.Args().Get(1)
					value := c.Args().Get(2)
					_, err := clientFromCtx(c).SetSecret(env, key, value)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Set %s in %s", key, env))
					return nil
				},
			},
			{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     "Remove a secret from an environment",
				ArgsUsage: "<environment> <key>",
				Action: func(c *cli.Context) error {
					if c.NArg() < 2 {
						return fmt.Errorf("usage: secrets rm <environment> <key>")
					}
					env := c.Args().Get(0)
					key := c.Args().Get(1)
					_, err := clientFromCtx(c).RemoveSecret(env, key)
					if err != nil {
						return err
					}
					printOK(fmt.Sprintf("Removed %s from %s", key, env))
					return nil
				},
			},
			{
				Name:      "import",
				Usage:     "Import secrets from an env file into an environment",
				ArgsUsage: "<environment> <file>",
				Action: func(c *cli.Context) error {
					if c.NArg() < 2 {
						return fmt.Errorf("usage: secrets import <environment> <file>")
					}
					env := c.Args().Get(0)
					path := c.Args().Get(1)

					f, err := os.Open(path)
					if err != nil {
						return fmt.Errorf("opening %s: %w", path, err)
					}
					defer f.Close()

					client := clientFromCtx(c)
					count := 0
					scanner := bufio.NewScanner(f)
					for scanner.Scan() {
						line := strings.TrimSpace(scanner.Text())
						if line == "" || strings.HasPrefix(line, "#") {
							continue
						}
						key, value, ok := strings.Cut(line, "=")
						if !ok {
							continue
						}
						key = strings.TrimSpace(key)
						value = strings.TrimSpace(value)
						if key == "" {
							continue
						}
						if _, err := client.SetSecret(env, key, value); err != nil {
							return fmt.Errorf("setting %s: %w", key, err)
						}
						count++
					}
					if err := scanner.Err(); err != nil {
						return fmt.Errorf("reading %s: %w", path, err)
					}
					printOK(fmt.Sprintf("Imported %d secrets into %s", count, env))
					return nil
				},
			},
		},
	}
}

