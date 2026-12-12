package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/ysfkarakaya/tulparos/internal/hooks"
	"github.com/ysfkarakaya/tulparos/internal/plugin"
)

func newPluginCmd() *cobra.Command {
	pluginCmd := &cobra.Command{
		Use:   "plugin",
		Short: "TulparOS Plugin DX — scaffold and test plugins locally (plan.md §11.3)",
	}

	initCmd := &cobra.Command{
		Use:   "init <plugin-id>",
		Short: "Scaffold a ready-to-run TulparOS sandbox-js plugin template",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id := args[0]
			dir := filepath.Join(".", id)
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return err
			}
			manifest := plugin.Manifest{
				ID:          id,
				Name:        id + " Plugin",
				Version:     "0.1.0",
				Author:      "TulparOS Developer",
				License:     "Apache-2.0",
				Description: "Custom TulparOS plugin scaffolded by tulpar plugin init",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"hooks:subscribe:domain.created", "filters:register:webserver.site_config.filter"},
				UISlots: []plugin.UISlotDecl{
					{Slot: "dashboard.widgets", ID: id + "-widget", Title: id, Description: "Custom plugin widget", Badge: "Custom"},
				},
				SettingsSchema: []plugin.SettingField{
					{Key: "custom_header", Label: "Custom X-Header Value", Type: "text", Default: "Powered-By-TulparOS"},
				},
			}
			mBytes, _ := json.MarshalIndent(manifest, "", "  ")
			if err := os.WriteFile(filepath.Join(dir, "plugin.json"), append(mBytes, '\n'), 0o640); err != nil {
				return err
			}
			script := `// TulparOS Plugin Entry (Tier 1: sandbox-js)
tulpar.log("Plugin loaded successfully!");

tulpar.addAction("domain.created", function(payload) {
  tulpar.log("New domain created: " + (payload.name || "unknown"));
});

tulpar.addFilter("webserver.site_config.filter", function(cfg) {
  var c = tulpar.getConfig() || {};
  var hdr = c.custom_header || "TulparOS";
  return cfg.replace(/\n\}$/, "\n\theader X-Tulpar-Plugin \"" + hdr + "\"\n}");
});
`
			if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte(script), 0o640); err != nil {
				return err
			}
			fmt.Printf("Scaffolded plugin at ./%s\n  Next: tulpar plugin dev ./%s\n", id, id)
			return nil
		},
	}

	devCmd := &cobra.Command{
		Use:   "dev <plugin-dir>",
		Short: "Validate plugin.json and test hooks/filters in isolated sandbox-js runtime",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			dir := args[0]
			mRaw, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
			if err != nil {
				return fmt.Errorf("read plugin.json: %w", err)
			}
			manifest, err := plugin.ParseManifest(mRaw)
			if err != nil {
				return err
			}
			scriptRaw, err := os.ReadFile(filepath.Join(dir, manifest.Entry))
			if err != nil {
				return fmt.Errorf("read entry %s: %w", manifest.Entry, err)
			}

			bus := hooks.NewBus()
			rt, err := plugin.LoadSandboxJS(manifest, string(scriptRaw), map[string]any{}, manifest.Permissions, bus, nil)
			if err != nil {
				return err
			}
			fmt.Printf("Plugin %s v%s loaded OK (%s)\n", manifest.ID, manifest.Version, manifest.Runtime)

			bus.DoAction(context.Background(), "domain.created", map[string]any{"name": "dev-test.local"})
			sample := "dev-test.local {\n\troot * /sites/dev-test.local/public_html\n}"
			out, _ := bus.ApplyFilters(context.Background(), "webserver.site_config.filter", sample, map[string]any{"domain": "dev-test.local"})
			fmt.Println("--- Logs ---")
			for _, l := range rt.Logs() {
				fmt.Println(" ", l)
			}
			fmt.Println("--- Filtered Caddyfile Preview ---")
			fmt.Println(out)
			return nil
		},
	}

	pluginCmd.AddCommand(initCmd, devCmd)
	return pluginCmd
}
