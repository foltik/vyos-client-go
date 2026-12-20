package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestUnit_PathComponents(t *testing.T) {
	cases := map[string][]string{
		"":                    {},
		"system":              {"system"},
		"interfaces ethernet": {"interfaces", "ethernet"},
	}
	for in, want := range cases {
		if got := pathComponents(in); !reflect.DeepEqual(got, want) {
			t.Errorf("pathComponents(%q) = %#v, want %#v", in, got, want)
		}
	}
}

func TestUnit_SetDeleteCommands(t *testing.T) {
	set, err := setCommands("interfaces dummy dum0", map[string]any{"address": "10.0.0.1/32"})
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"op": "set", "path": []string{"interfaces", "dummy", "dum0", "address"}, "value": "10.0.0.1/32"}}
	if !reflect.DeepEqual(set, want) {
		t.Errorf("setCommands = %#v, want %#v", set, want)
	}

	del, err := deleteCommands("interfaces dummy dum0", []any{"address"})
	if err != nil {
		t.Fatal(err)
	}
	if del[0]["op"] != "delete" || del[0]["value"] != "address" {
		t.Errorf("deleteCommands = %#v", del)
	}
}

func fakeVyOS(t *testing.T, handler func(endpoint string, data map[string]any, w http.ResponseWriter)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		endpoint := r.URL.Path[1:]
		if r.Method == http.MethodGet {
			handler(endpoint, nil, w)
			return
		}
		_ = r.ParseForm()
		data := map[string]any{}
		if raw := r.FormValue("data"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &data); err != nil {
				t.Errorf("bad request payload: %v", err)
			}
		}
		handler(endpoint, data, w)
	}))
}

func TestUnit_ExistsAndReturnValues(t *testing.T) {
	srv := fakeVyOS(t, func(endpoint string, data map[string]any, w http.ResponseWriter) {
		if endpoint != "retrieve" {
			t.Errorf("unexpected endpoint %q", endpoint)
		}
		switch data["op"] {
		case "exists":
			_, _ = w.Write([]byte(`{"success":true,"data":true,"error":null}`))
		case "returnValues":
			_, _ = w.Write([]byte(`{"success":true,"data":["1.1.1.1","8.8.8.8"],"error":null}`))
		default:
			t.Errorf("unexpected op %v", data["op"])
		}
	})
	defer srv.Close()

	c := New(srv.URL, "test")
	ok, err := c.Config.Exists(context.Background(), "service https api")
	if err != nil || !ok {
		t.Fatalf("Exists = %v, %v", ok, err)
	}
	vals, err := c.Config.ReturnValues(context.Background(), "protocols failover route 0.0.0.0/0 next-hop 192.168.62.1 check target")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(vals, []string{"1.1.1.1", "8.8.8.8"}) {
		t.Errorf("ReturnValues = %#v", vals)
	}
}

func TestUnit_InfoService(t *testing.T) {
	srv := fakeVyOS(t, func(endpoint string, _ map[string]any, w http.ResponseWriter) {
		if endpoint != "info" {
			t.Errorf("unexpected endpoint %q", endpoint)
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"version":"2026.11","hostname":"vyos-primary","banner":"Welcome to VyOS"},"error":null}`))
	})
	defer srv.Close()

	info, err := New(srv.URL, "test").Info.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "2026.11" || info.Hostname != "vyos-primary" || info.Banner != "Welcome to VyOS" {
		t.Errorf("info = %#v", info)
	}
}

func TestUnit_OpModeAndImage(t *testing.T) {
	seen := map[string]map[string]any{}
	srv := fakeVyOS(t, func(endpoint string, data map[string]any, w http.ResponseWriter) {
		seen[endpoint] = data
		_, _ = w.Write([]byte(`{"success":true,"data":"output text\n","error":null}`))
	})
	defer srv.Close()

	c := New(srv.URL, "test")
	out, err := c.OpMode.Show(context.Background(), []string{"system", "image"})
	if err != nil || out != "output text\n" {
		t.Fatalf("Show = %q, %v", out, err)
	}
	if _, err := c.Images.Add(context.Background(), "https://example.org/vyos.iso"); err != nil {
		t.Fatal(err)
	}
	if seen["show"]["op"] != "show" || seen["image"]["op"] != "add" {
		t.Errorf("payloads = %#v", seen)
	}
}

func TestUnit_SetConfirmSendsCommitConfirm(t *testing.T) {
	var got map[string]any
	srv := fakeVyOS(t, func(endpoint string, data map[string]any, w http.ResponseWriter) {
		if endpoint != "configure" {
			t.Errorf("unexpected endpoint %q", endpoint)
		}
		got = data
		_, _ = w.Write([]byte(`{"success":true,"data":null,"error":null}`))
	})
	defer srv.Close()

	c := New(srv.URL, "test")
	if err := c.Config.SetConfirm(context.Background(), "system host-name", "rtr01", 5); err != nil {
		t.Fatal(err)
	}
	if got["confirm_time"] != float64(5) {
		t.Errorf("confirm_time not sent: %#v", got)
	}
	if _, ok := got["commands"].([]any); !ok {
		t.Errorf("commands list not sent: %#v", got)
	}
}
