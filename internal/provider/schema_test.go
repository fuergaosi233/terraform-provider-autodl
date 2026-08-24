package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	frameworkprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/fuergaosi233/terraform-provider-autodl/internal/autodl"
)

func TestProviderSchemaIsValid(t *testing.T) {
	t.Parallel()
	implementation := New("test")()
	var response frameworkprovider.SchemaResponse
	implementation.Schema(context.Background(), frameworkprovider.SchemaRequest{}, &response)
	for _, diagnostic := range response.Schema.ValidateImplementation(context.Background()) {
		if diagnostic.Severity().String() == "Error" {
			t.Errorf("provider schema: %s: %s", diagnostic.Summary(), diagnostic.Detail())
		}
	}
}

func TestDestroyPowersOffBeforeRelease(t *testing.T) {
	t.Parallel()
	var mutex sync.Mutex
	status := "running"
	paths := make([]string, 0, 5)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		paths = append(paths, request.Method+" "+request.URL.Path)
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/v1/dev/instance/pro/status":
			_ = json.NewEncoder(writer).Encode(map[string]any{"code": "Success", "data": status, "msg": ""})
		case "/api/v1/dev/instance/pro/power_off":
			status = "stopped"
			_ = json.NewEncoder(writer).Encode(map[string]any{"code": "Success", "data": nil, "msg": ""})
		case "/api/v1/dev/instance/pro/release":
			if status != "stopped" {
				t.Errorf("release called while status=%q", status)
			}
			status = "released"
			_ = json.NewEncoder(writer).Encode(map[string]any{"code": "Success", "data": nil, "msg": ""})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	implementation := &proInstanceResource{client: &configuredClient{
		API:              autodl.NewClient(server.URL, "test", time.Second, time.Millisecond, 0),
		OperationTimeout: time.Second,
		PollInterval:     time.Millisecond,
	}}
	if err := implementation.stopAndRelease(context.Background(), "pro-test"); err != nil {
		t.Fatal(err)
	}

	mutex.Lock()
	defer mutex.Unlock()
	want := []string{
		"GET /api/v1/dev/instance/pro/status",
		"POST /api/v1/dev/instance/pro/power_off",
		"GET /api/v1/dev/instance/pro/status",
		"POST /api/v1/dev/instance/pro/release",
		"GET /api/v1/dev/instance/pro/status",
	}
	if len(paths) != len(want) {
		t.Fatalf("paths=%v, want=%v", paths, want)
	}
	for index := range want {
		if paths[index] != want[index] {
			t.Fatalf("paths=%v, want=%v", paths, want)
		}
	}
}

func TestProInstanceSchemaIsValid(t *testing.T) {
	t.Parallel()
	implementation := NewProInstanceResource()
	var response resource.SchemaResponse
	implementation.Schema(context.Background(), resource.SchemaRequest{}, &response)
	for _, diagnostic := range response.Schema.ValidateImplementation(context.Background()) {
		if diagnostic.Severity().String() == "Error" {
			t.Errorf("resource schema: %s: %s", diagnostic.Summary(), diagnostic.Detail())
		}
	}
}
