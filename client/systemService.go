package client

import "context"

// SystemService controls the appliance itself (/reboot, /poweroff).
type SystemService struct{ client *Client }

// Reboot reboots immediately.
func (svc *SystemService) Reboot(ctx context.Context) error {
	return svc.reboot(ctx, "reboot", []string{"now"})
}

// RebootIn schedules a reboot in N minutes.
func (svc *SystemService) RebootIn(ctx context.Context, minutes string) error {
	return svc.reboot(ctx, "reboot", []string{"in", minutes})
}

// Poweroff powers the system off immediately.
func (svc *SystemService) Poweroff(ctx context.Context) error {
	return svc.reboot(ctx, "poweroff", []string{"now"})
}

func (svc *SystemService) reboot(ctx context.Context, endpoint string, path []string) error {
	_, err := svc.client.Request(ctx, endpoint, map[string]any{
		"op":   endpoint,
		"path": path,
	})
	return err
}
