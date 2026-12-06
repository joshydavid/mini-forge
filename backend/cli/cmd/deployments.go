package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
)

type deployment struct {
	ID         int    `json:"id"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	DeployedBy string `json:"deployed_by"`
	DeployedAt string `json:"deployed_at"`
}

var deploymentsCmd = &cobra.Command{
	Use:   "deployments [service]",
	Short: "List deployments for a service",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		name := args[0]
		url := fmt.Sprintf("%s/api/v1/services/%s/deployments", baseURL, name)

		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("X-Team", "platform")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Println("error:", err)
			os.Exit(1)
		}
		defer resp.Body.Close()

		var deps []deployment
		if err := json.NewDecoder(resp.Body).Decode(&deps); err != nil {
			fmt.Println("error:", err)
			os.Exit(1)
		}

		table := tablewriter.NewTable(os.Stdout)
		table.Header("Version", "Status", "Deployed By", "Deployed At")
		for _, d := range deps {
			status := d.Status
			if status == "healthy" {
				status = "✓ healthy"
			}
			table.Append(d.Version, status, d.DeployedBy, d.DeployedAt)
		}
		table.Render()
	},
}

func init() {
	rootCmd.AddCommand(deploymentsCmd)
}
