package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"
)

type serviceDetail struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	RepoURL       string `json:"repo_url"`
	OwnerTeam     string `json:"owner_team"`
	LatestVersion string `json:"latest_version"`
	LatestStatus  string `json:"latest_status"`
}

var serviceCmd = &cobra.Command{
	Use:   "service [name]",
	Short: "Show one service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		url := fmt.Sprintf("%s/api/v1/services/%s", baseURL, name)

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Team", "platform")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			fmt.Fprintf(os.Stderr, "service not found: %s\n", name)
			os.Exit(1)
		}

		var svc serviceDetail
		if err := json.NewDecoder(resp.Body).Decode(&svc); err != nil {
			return err
		}

		status := svc.LatestStatus
		if status == "healthy" {
			status = "✓ healthy"
		}

		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Name:     %s\n", svc.Name)
		fmt.Fprintf(out, "Team:     %s\n", svc.OwnerTeam)
		fmt.Fprintf(out, "Repo:     %s\n", svc.RepoURL)
		fmt.Fprintf(out, "Version:  %s\n", svc.LatestVersion)
		fmt.Fprintf(out, "Status:   %s\n", status)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(serviceCmd)
}
