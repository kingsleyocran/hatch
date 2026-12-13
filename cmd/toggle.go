package cmd

import (
	"fmt"

	"github.com/kingsleyocran/hatch/internal/config"
	"github.com/kingsleyocran/hatch/internal/daemon"
	"github.com/spf13/cobra"
)

func isValidState(s string) bool {
	switch s {
	case "auto", "on", "off":
		return true
	}
	return false
}

var toggleCmd = &cobra.Command{
	Use:   "toggle <domain> <on|off|auto>",
	Short: "Set whether a domain routes: on (force live), off (never), or auto",
	Long: "Controls which domain routes on a shared port. 'on' forces a domain live " +
		"and forces its same-port siblings off; 'off' never routes it; 'auto' (default) " +
		"lets the running project's folder decide.",
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		domain, state := args[0], args[1]
		if !isValidState(state) {
			return fmt.Errorf("invalid state %q (want on, off, or auto)", state)
		}

		cfg, err := config.Load(config.DefaultPath())
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		c := daemon.NewClient(cfg.SocketPath())
		if err := c.SetState(domain, state); err != nil {
			return err
		}
		fmt.Printf("✓ %s → %s\n", domain, state)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(toggleCmd)
}
