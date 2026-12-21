package client

import "context"

// OpModeService runs operational-mode style commands that return free text
// (/show, /generate, /reset, /renew, /reconnect, /import-pki).
type OpModeService struct{ client *Client }

func (svc *OpModeService) run(ctx context.Context, endpoint, op string, path []string) (string, error) {
	resp, err := svc.client.Request(ctx, endpoint, map[string]any{
		"op":   op,
		"path": path,
	})
	if err != nil {
		return "", err
	}
	out, _ := resp.(string)
	return out, nil
}

// Show runs an operational show command, e.g.
// Show(ctx, []string{"system", "image"}).
func (svc *OpModeService) Show(ctx context.Context, path []string) (string, error) {
	return svc.run(ctx, "show", "show", path)
}

// ShowConfigurationCommands returns the running configuration as flat set
// commands (equivalent to `show configuration commands`).
func (svc *OpModeService) ShowConfigurationCommands(ctx context.Context) (string, error) {
	return svc.run(ctx, "show", "show", []string{"configuration", "commands"})
}

// Generate runs a generate command, e.g. []string{"pki", "wireguard", "key-pair"}.
func (svc *OpModeService) Generate(ctx context.Context, path []string) (string, error) {
	return svc.run(ctx, "generate", "generate", path)
}

// Reset runs a reset command.
func (svc *OpModeService) Reset(ctx context.Context, path []string) (string, error) {
	return svc.run(ctx, "reset", "reset", path)
}

// Renew runs a renew command (e.g. DHCP lease renewal).
func (svc *OpModeService) Renew(ctx context.Context, path []string) (string, error) {
	return svc.run(ctx, "renew", "renew", path)
}

// Reconnect brings a connection-oriented interface down and up again.
func (svc *OpModeService) Reconnect(ctx context.Context, path []string) (string, error) {
	return svc.run(ctx, "reconnect", "reconnect", path)
}

// ImportPki imports a PKI object from an external source. op is typically
// "import" or "delete"; passphrase is optional.
func (svc *OpModeService) ImportPki(ctx context.Context, op string, path []string, passphrase string) (string, error) {
	payload := map[string]any{"op": op, "path": path}
	if passphrase != "" {
		payload["passphrase"] = passphrase
	}
	resp, err := svc.client.Request(ctx, "import-pki", payload)
	if err != nil {
		return "", err
	}
	out, _ := resp.(string)
	return out, nil
}
