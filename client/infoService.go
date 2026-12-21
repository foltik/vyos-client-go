package client

import (
	"context"
	"errors"
	"strconv"
)

// Info is the /info response.
type Info struct {
	Version  string
	Hostname string
	Banner   string
}

// InfoService reads general system information. /info is public (no API key).
type InfoService struct{ client *Client }

// Get returns version, hostname and banner.
func (svc *InfoService) Get(ctx context.Context) (*Info, error) {
	return svc.GetFields(ctx, true, true)
}

// GetFields controls which optional fields are requested (the API omits the
// ones disabled here; banner is always returned).
func (svc *InfoService) GetFields(ctx context.Context, version, hostname bool) (*Info, error) {
	resp, err := svc.client.RequestGet(ctx, "info", map[string]string{
		"version":  strconv.FormatBool(version),
		"hostname": strconv.FormatBool(hostname),
	})
	if err != nil {
		return nil, err
	}

	data, ok := resp.(map[string]any)
	if !ok {
		return nil, errors.New("received unexpected repsonse format from server")
	}

	get := func(k string) string {
		s, _ := data[k].(string)
		return s
	}
	return &Info{Version: get("version"), Hostname: get("hostname"), Banner: get("banner")}, nil
}
