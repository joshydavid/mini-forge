package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/spf13/cobra"
)

type deployResponse struct {
	ID         int    `json:"id"`
	ServiceID  int    `json:"service_id"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	DeployedBy string `json:"deployed_by"`
	DeployedAt string `json:"deployed_at"`
}

type errorResponse struct {
	Error string `json:"error"`
}

var outputFormat string

var deployCmd = &cobra.Command{
	Use:   "deploy [service] [version]",
	Short: "Deploy a version of a service",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		name, version := args[0], args[1]
		url := fmt.Sprintf("%s/api/v1/services/%s/deployments", baseURL, name)

		body, _ := json.Marshal(map[string]string{
			"version":     version,
			"deployed_by": "forge-cli",
		})
		req, err := http.NewRequest("POST", url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Team", "platform")
		key, err := cmd.Flags().GetString("idempotency-key")
		if err != nil {
			return err
		}
		if key == "" {
			key = fmt.Sprintf("forge-cli-%s-%s", name, version)
		}
		req.Header.Set("Idempotency-Key", key)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		// Fail first — don't print "Deploy started" on a 400/404/500.
		if resp.StatusCode >= 400 {
			var errBody errorResponse
			if err := json.NewDecoder(resp.Body).Decode(&errBody); err != nil {
				return fmt.Errorf("deploy failed: %s", resp.Status)
			}
			if outputFormat == "json" {
				fmt.Printf("{\"error\": %q}\n", errBody.Error)
			} else {
				fmt.Printf("✗ Deploy failed: %s\n", errBody.Error)
			}
			return fmt.Errorf("deploy failed: %s", errBody.Error)
		}

		if outputFormat == "json" {
			var raw json.RawMessage
			if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
				return err
			}
			fmt.Println(string(raw))
			return nil
		}

		var dep deployResponse
		if err := json.NewDecoder(resp.Body).Decode(&dep); err != nil {
			return err
		}

		out := cmd.OutOrStdout()

		if resp.Header.Get("Idempotency-Replayed") == "true" {
			fmt.Fprintf(out, "Idempotent retry matched deployment #%d. No new rollout started.\n", dep.ID)
		} else if resp.StatusCode == http.StatusAccepted {
			fmt.Fprintln(out, "Deploy queued behind earlier requests for this service")
		} else {
			fmt.Fprintln(out, "✓ Deploy started")
		}
		fmt.Fprintln(out, "────────────────────")
		fmt.Fprintf(out, "  Service:   %s\n", name)
		fmt.Fprintf(out, "  Version:   %s\n", dep.Version)
		fmt.Fprintf(out, "  ID:        %d\n", dep.ID)
		fmt.Fprintf(out, "  Status:    %s\n", dep.Status)
		fmt.Fprintf(out, "  By:        %s\n", dep.DeployedBy)
		fmt.Fprintf(out, "  At:        %s\n", dep.DeployedAt)
		fmt.Fprintf(out, "  Response:  HTTP %s\n", resp.Status)
		return nil
	},
}

func init() {
	deployCmd.Flags().String("idempotency-key", "", "Unique attempt key, defaults to forge-cli-<service>-<version>. Reuse for retries.")
	deployCmd.Flags().StringVarP(&outputFormat, "output", "o", "", "Output format: json for raw API response")
	rootCmd.AddCommand(deployCmd)
}
