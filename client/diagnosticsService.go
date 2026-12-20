package client

import "context"

// DiagnosticsService exposes /ping, /traceroute and the background operations
// log (/retrieve/background-operations).
type DiagnosticsService struct{ client *Client }

// Ping pings `host` (count defaults to 5 when <= 0) and returns the output.
func (svc *DiagnosticsService) Ping(ctx context.Context, host string, count int, vrf string) (string, error) {
	payload := map[string]any{"op": "ping", "host": host}
	if count > 0 {
		payload["count"] = count
	}
	if vrf != "" {
		payload["vrf"] = vrf
	}
	resp, err := svc.client.Request(ctx, "ping", payload)
	if err != nil {
		return "", err
	}
	out, _ := resp.(string)
	return out, nil
}

// Traceroute traces the path to `host` and returns the output.
func (svc *DiagnosticsService) Traceroute(ctx context.Context, host string, vrf string) (string, error) {
	payload := map[string]any{"op": "traceroute", "host": host}
	if vrf != "" {
		payload["vrf"] = vrf
	}
	resp, err := svc.client.Request(ctx, "traceroute", payload)
	if err != nil {
		return "", err
	}
	out, _ := resp.(string)
	return out, nil
}

// BackgroundOperations returns the list of unfinished background operations.
func (svc *DiagnosticsService) BackgroundOperations(ctx context.Context) (any, error) {
	return svc.client.Request(ctx, "retrieve/background-operations", map[string]any{})
}
