package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

type Client struct {
	url   string
	key   string
	resty *resty.Client

	mutex *sync.Mutex

	Config *ConfigService
	// Sections manages configuration sections/subtrees (/configure-section).
	Sections *SectionService
	// OpMode runs operational-mode style commands (/show, /generate, /reset,
	// /renew, /reconnect, /import-pki).
	OpMode *OpModeService
	// System controls the appliance (/reboot, /poweroff).
	System *SystemService
	// Images manages system images (/image).
	Images *ImageService
	// ContainerImages manages container images (/container-image).
	ContainerImages *ContainerImageService
	// Info reads general system information (/info, public GET).
	Info *InfoService
	// Diagnostics exposes /ping, /traceroute and /retrieve/background-operations.
	Diagnostics *DiagnosticsService
}

// ConfigService talks to /retrieve, /configure and /config-file.
//
// It keeps an optional cache of the whole configuration tree (see ShowAny) so
// that several reads result in a single API call. Any write invalidates it.
type ConfigService struct {
	client *Client

	mutex         *sync.Mutex
	showTreeCache *map[string]any
}

func New(url string, key string) *Client {
	return NewWithClient(&http.Client{Timeout: 10 * time.Second}, url, key)
}

func NewWithClient(c *http.Client, url string, key string) *Client {
	client := &Client{
		url:   url,
		key:   key,
		resty: resty.NewWithClient(c),
		mutex: &sync.Mutex{},
	}

	client.Config = &ConfigService{client: client, mutex: &sync.Mutex{}}
	client.Sections = &SectionService{client}
	client.OpMode = &OpModeService{client}
	client.System = &SystemService{client}
	client.Images = &ImageService{client}
	client.ContainerImages = &ContainerImageService{client}
	client.Info = &InfoService{client}
	client.Diagnostics = &DiagnosticsService{client}

	return client
}

type response struct {
	Success bool
	Data    any
	Error   *string
}

// decodeResponse unmarshals a VyOS API response envelope and turns an API
// level error into a Go error.
func decodeResponse(body []byte) (any, error) {
	r := new(response)
	if err := json.Unmarshal(body, r); err != nil {
		return nil, err
	}
	if r.Error != nil {
		return nil, errors.New(*r.Error)
	}
	return r.Data, nil
}

// Post a raw request with `payload` to `endpoint`.
func (c *Client) Request(ctx context.Context, endpoint string, payload any) (any, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, errors.New("failed to marshal request payload")
	}

	url := c.url + "/" + endpoint
	c.mutex.Lock()
	resp, err := c.resty.R().
		SetContext(ctx).
		SetFormData(map[string]string{
			"key":  c.key,
			"data": string(data),
		}).
		Post(url)
	c.mutex.Unlock()
	if err != nil {
		return nil, err
	}

	if statusCode := resp.StatusCode(); statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf(
			"received non-successful (%d) response from vyos api (%s).\n%s",
			statusCode,
			url,
			resp.Body(),
		)
	}

	return decodeResponse(resp.Body())
}

// Get performs an HTTP GET request to `endpoint` with optional query
// parameters. Used by public endpoints such as /info.
func (c *Client) RequestGet(ctx context.Context, endpoint string, query map[string]string) (any, error) {
	url := c.url + "/" + endpoint
	c.mutex.Lock()
	req := c.resty.R().SetContext(ctx)
	if len(query) > 0 {
		req = req.SetQueryParams(query)
	}
	resp, err := req.Get(url)
	c.mutex.Unlock()
	if err != nil {
		return nil, err
	}

	if statusCode := resp.StatusCode(); statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf(
			"received non-successful (%d) response from vyos api (%s).\n%s",
			statusCode,
			url,
			resp.Body(),
		)
	}

	return decodeResponse(resp.Body())
}

// InvalidateCache drops the cached configuration tree. Called after every
// write so that ShowAny does not return stale data.
func (svc *ConfigService) InvalidateCache() {
	svc.mutex.Lock()
	svc.showTreeCache = nil
	svc.mutex.Unlock()
}

// Return the configuration tree at the specified path.
func (svc *ConfigService) Show(ctx context.Context, path string) (any, error) {
	components := strings.Split(path, " ")
	terminal := components[len(components)-1]

	path_components := components
	if path == "" {
		path_components = []string{}
	}

	resp, err := svc.client.Request(ctx, "retrieve", map[string]any{
		"op":   "showConfig",
		"path": path_components,
	})
	if err != nil {
		if strings.Contains(err.Error(), "specified path is empty") {
			// If we get an empty path error, consume it and return nil
			return nil, nil
		} else {
			return nil, err
		}
	}

	obj, ok := resp.(map[string]any)
	if !ok {
		return nil, errors.New("received unexpected repsonse format from server")
	}

	val, ok := obj[terminal]
	if ok {
		return val, nil
	} else {
		return obj, nil
	}
}

// ShowAny returns the value at `path` from the full configuration tree,
// fetching the tree once and caching it. Unlike Show it preserves list/tag
// nodes as returned by the API (use it for multi-value paths).
func (svc *ConfigService) ShowAny(ctx context.Context, path string) (any, error) {
	svc.mutex.Lock()
	if svc.showTreeCache == nil {
		resp, err := svc.client.Request(ctx, "retrieve", map[string]any{
			"op":   "showConfig",
			"path": []string{},
		})
		if err != nil {
			svc.mutex.Unlock()
			if strings.Contains(err.Error(), "specified path is empty") {
				return nil, nil
			}
			return nil, err
		}

		obj, ok := resp.(map[string]any)
		if !ok {
			svc.mutex.Unlock()
			return nil, errors.New("received unexpected repsonse format from server")
		}
		svc.showTreeCache = &obj
	}
	svc.mutex.Unlock()

	var val any = *svc.showTreeCache
	for _, component := range strings.Split(path, " ") {
		if component == "" {
			continue
		}
		tree, ok := val.(map[string]any)
		if !ok {
			return nil, nil
		}
		obj, ok := tree[component]
		if !ok {
			return nil, nil
		}
		val = obj
	}

	return val, nil
}

// ShowTree returns the configuration subtree at `path` as a map.
func (svc *ConfigService) ShowTree(ctx context.Context, path string) (map[string]any, error) {
	obj, err := svc.ShowAny(ctx, path)
	if err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, nil
	}

	result, ok := obj.(map[string]any)
	if !ok {
		return nil, errors.New("path '" + path + "' exists but it is not a tree")
	}
	return result, nil
}

// Exists reports whether any configuration exists at `path` (/retrieve op
// "exists"). It is cheaper than Show and never errors on a missing path.
func (svc *ConfigService) Exists(ctx context.Context, path string) (bool, error) {
	resp, err := svc.client.Request(ctx, "retrieve", map[string]any{
		"op":   "exists",
		"path": pathComponents(path),
	})
	if err != nil {
		return false, err
	}
	result, _ := resp.(bool)
	return result, nil
}

// ReturnValues returns the values of a multi-valued node at `path`
// (/retrieve op "returnValues").
func (svc *ConfigService) ReturnValues(ctx context.Context, path string) ([]string, error) {
	resp, err := svc.client.Request(ctx, "retrieve", map[string]any{
		"op":   "returnValues",
		"path": pathComponents(path),
	})
	if err != nil {
		return nil, err
	}

	switch v := resp.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out, nil
	case string:
		return []string{v}, nil
	case nil:
		return []string{}, nil
	default:
		return nil, errors.New("received unexpected repsonse format from server")
	}
}

// ShowFormatted returns the configuration at `path` in the requested format
// (/retrieve "configFormat", e.g. "json" or "commands").
func (svc *ConfigService) ShowFormatted(ctx context.Context, path string, format string) (any, error) {
	return svc.client.Request(ctx, "retrieve", map[string]any{
		"op":           "showConfig",
		"path":         pathComponents(path),
		"configFormat": format,
	})
}

// Set the configuration at the specified path.
//
// If `value` is a string it will be directly set. For lists maps, and any
// nesting of those types, each individual value will be set in a batch.
func (svc *ConfigService) Set(ctx context.Context, path string, value any) error {
	return svc.SetConfirm(ctx, path, value, 0)
}

// SetConfirm behaves like Set but asks the API for a commit-confirm window:
// if the change is not confirmed with Confirm within `confirmTime` minutes it
// is automatically rolled back. A confirmTime of 0 commits immediately.
func (svc *ConfigService) SetConfirm(ctx context.Context, path string, value any, confirmTime int) error {
	commands, err := setCommands(path, value)
	if err != nil {
		return err
	}
	err = svc.applyConfiguration(ctx, commands, confirmTime)
	if err == nil {
		svc.InvalidateCache()
	}
	return err
}

// Delete values at the specified path.
//
// If `value` is nil or zero length the whole `path` will be deleted.
// If `value` is a string it will be directly deleted. For lists maps, and any
// nesting of those types, each individual value will be deleted in a batch.
func (svc *ConfigService) Delete(ctx context.Context, path string, value ...any) error {
	return svc.DeleteConfirm(ctx, path, 0, value...)
}

// DeleteConfirm behaves like Delete but with a commit-confirm window (see
// SetConfirm).
func (svc *ConfigService) DeleteConfirm(ctx context.Context, path string, confirmTime int, value ...any) error {
	var (
		commands []map[string]any
		err      error
	)
	if value == nil || len(value) == 0 {
		commands = append(commands, map[string]any{
			"op":   "delete",
			"path": strings.Split(path, " "),
		})
	} else {
		commands, err = deleteCommands(path, value)
		if err != nil {
			return err
		}
	}
	err = svc.applyConfiguration(ctx, commands, confirmTime)
	if err == nil {
		svc.InvalidateCache()
	}
	return err
}

// applyConfiguration sends a list of set/delete operations to /configure. When
// confirmTime > 0 the request is sent as a command list with a commit-confirm
// timeout.
func (svc *ConfigService) applyConfiguration(ctx context.Context, commands []map[string]any, confirmTime int) error {
	if confirmTime > 0 {
		_, err := svc.client.Request(ctx, "configure", map[string]any{
			"commands":     commands,
			"confirm_time": confirmTime,
		})
		return err
	}
	_, err := svc.client.Request(ctx, "configure", commands)
	return err
}

// Confirm stops a commit-confirm reload timer, keeping the changes.
func (svc *ConfigService) Confirm(ctx context.Context) error {
	_, err := svc.client.Request(ctx, "config-file", map[string]any{
		"op": "confirm",
	})
	return err
}

// Save the running configuration to the default startup configuration
func (svc *ConfigService) Save(ctx context.Context) error {
	_, err := svc.client.Request(ctx, "config-file", map[string]any{
		"op": "save",
	})
	return err
}

// Save the running configuration to the specified file
func (svc *ConfigService) SaveFile(ctx context.Context, file string) error {
	_, err := svc.client.Request(ctx, "config-file", map[string]any{
		"op":   "save",
		"file": file,
	})
	return err
}

// Load a configuration file
func (svc *ConfigService) LoadFile(ctx context.Context, file string) error {
	_, err := svc.client.Request(ctx, "config-file", map[string]any{
		"op":   "load",
		"file": file,
	})
	if err == nil {
		svc.InvalidateCache()
	}
	return err
}

// Merge a configuration file into the running configuration
func (svc *ConfigService) MergeFile(ctx context.Context, file string) error {
	_, err := svc.client.Request(ctx, "config-file", map[string]any{
		"op":   "merge",
		"file": file,
	})
	if err == nil {
		svc.InvalidateCache()
	}
	return err
}

// MergeString merges a configuration (set-command syntax) string.
func (svc *ConfigService) MergeString(ctx context.Context, config string) error {
	_, err := svc.client.Request(ctx, "config-file", map[string]any{
		"op":     "merge",
		"string": config,
	})
	if err == nil {
		svc.InvalidateCache()
	}
	return err
}

func pathComponents(path string) []string {
	if path == "" {
		return []string{}
	}
	return strings.Split(path, " ")
}

func setCommands(path string, value any) ([]map[string]any, error) {
	flat, err := Flatten(value)
	if err != nil {
		return nil, err
	}

	commands := []map[string]any{}
	for _, pair := range flat {
		subpath, value := pair[0], pair[1]

		prefixpath := path
		if len(prefixpath) > 0 && len(subpath) > 0 {
			prefixpath += " "
		}
		prefixpath += subpath

		commands = append(commands, map[string]any{
			"op":    "set",
			"path":  strings.Split(prefixpath, " "),
			"value": value,
		})
	}
	return commands, nil
}

func deleteCommands(path string, value []any) ([]map[string]any, error) {
	flat, err := Flatten(value)
	if err != nil {
		return nil, err
	}

	commands := []map[string]any{}
	for _, pair := range flat {
		subpath, value := pair[0], pair[1]

		prefixpath := path
		if len(prefixpath) > 0 && len(subpath) > 0 {
			prefixpath += " "
		}
		prefixpath += subpath

		commands = append(commands, map[string]any{
			"op":    "delete",
			"path":  strings.Split(prefixpath, " "),
			"value": value,
		})
	}
	return commands, nil
}
