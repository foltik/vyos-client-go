package client

import (
	"context"
	"errors"
)

// ImageService manages VyOS system images through /image.
type ImageService struct{ client *Client }

// Add installs a system image from a URL (ISO) and returns the command output.
func (svc *ImageService) Add(ctx context.Context, url string) (string, error) {
	resp, err := svc.client.Request(ctx, "image", map[string]any{
		"op":  "add",
		"url": url,
	})
	if err != nil {
		return "", err
	}
	out, ok := resp.(string)
	if !ok {
		return "", errors.New("received unexpected repsonse format from server")
	}
	return out, nil
}

// Delete removes an installed image by name and returns the command output.
func (svc *ImageService) Delete(ctx context.Context, name string) (string, error) {
	resp, err := svc.client.Request(ctx, "image", map[string]any{
		"op":   "delete",
		"name": name,
	})
	if err != nil {
		return "", err
	}
	out, ok := resp.(string)
	if !ok {
		return "", errors.New("received unexpected repsonse format from server")
	}
	return out, nil
}
