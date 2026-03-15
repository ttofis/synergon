package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func statusCommand() *cli.Command {
	return &cli.Command{
		Name:  "status",
		Usage: "Show server resource allocation status",
		Action: func(c *cli.Context) error {
			data, err := clientFromCtx(c).Status()
			if err != nil {
				return err
			}
			var s struct {
				TotalCPUs            int64 `json:"total_cpus"`
				TotalMemMB           int64 `json:"total_mem_mb"`
				MemMBAlloc           int64 `json:"mem_mb_allocated"`
				MaxMemPerContainerMB int64 `json:"max_mem_per_container_mb"`
				DedicatedCPUs        int64 `json:"dedicated_cpus"`
				DedicatedCPUsAlloc   int64 `json:"dedicated_cpus_allocated"`
				SharedCPUs           int64 `json:"shared_cpus"`
				SharedCPUsAlloc      int64 `json:"shared_cpus_allocated"`
				SharedCoresPerCore   int64 `json:"shared_cores_per_core"`
				PhysicalCoresUsed    int64 `json:"physical_cores_used"`
				Running              int   `json:"running"`
				MaxContainers        int   `json:"max_containers"`
			}
			if err := mustUnmarshal(data, &s); err != nil {
				return err
			}

			maxStr := "unlimited"
			if s.MaxContainers > 0 {
				maxStr = fmt.Sprintf("%d", s.MaxContainers)
			}

			memPerContainer := "unlimited"
			if s.MaxMemPerContainerMB > 0 {
				memPerContainer = fmt.Sprintf("%d MB", s.MaxMemPerContainerMB)
			}

			printKV(
				"Running containers", fmt.Sprintf("%d / %s", s.Running, maxStr),
				"Physical cores used", fmt.Sprintf("%d / %d", s.PhysicalCoresUsed, s.TotalCPUs),
				"Dedicated CPUs", fmt.Sprintf("%d / %d used", s.DedicatedCPUsAlloc, s.DedicatedCPUs),
				"Shared CPUs", fmt.Sprintf("%d / %d used (%d cores, %d per core)", s.SharedCPUsAlloc, s.SharedCPUs*s.SharedCoresPerCore, s.SharedCPUs, s.SharedCoresPerCore),
				"Memory", fmt.Sprintf("%d / %d MB used", s.MemMBAlloc, s.TotalMemMB),
				"Max mem/container", memPerContainer,
			)
			return nil
		},
	}
}
