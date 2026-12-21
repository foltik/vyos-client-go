package client

import "context"

// SectionService manages configuration at section/tree level through the
// /configure-section endpoint (VyOS 1.4+).
type SectionService struct{ client *Client }

// Set applies a configuration section under `path`. `op` is typically "set"
// or "delete".
func (svc *SectionService) Set(ctx context.Context, op string, path []string, section map[string]any) error {
	_, err := svc.client.Request(ctx, "configure-section", map[string]any{
		"op":      op,
		"path":    path,
		"section": section,
	})
	return err
}

// Tree applies `op` to the configuration tree selected by `mask`, replacing it
// with `config`. This is the declarative, whole-subtree form.
func (svc *SectionService) Tree(ctx context.Context, op string, mask, config map[string]any) error {
	_, err := svc.client.Request(ctx, "configure-section", map[string]any{
		"op":     op,
		"mask":   mask,
		"config": config,
	})
	return err
}

// Commands applies a list of section commands in a single transaction.
func (svc *SectionService) Commands(ctx context.Context, commands []map[string]any) error {
	_, err := svc.client.Request(ctx, "configure-section", map[string]any{
		"commands": commands,
	})
	return err
}
