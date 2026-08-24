package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGetPrintsSafeSnapshotOnly(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "secret-token" {
			t.Fatalf("missing auth header")
		}
		switch request.URL.Path {
		case "/api/v1/dev/instance/pro/status":
			writeEnvelope(writer, `"running"`)
		case "/api/v1/dev/instance/pro/snapshot":
			writeEnvelope(writer, `{"region_sign":"west-B1","payg_price":15940,"origin_pay_price":20000,"snapshot_gpu_alias_name":"RTX PRO 6000","proxy_host":"connect.example","ssh_port":29009,"root_password":"must-not-print","jupyter_token":"must-not-print-either"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	a := testApp(&stdout, &stderr, server.URL)
	if code := a.run([]string{"get", "--json", "pro-123456"}); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "must-not-print") || strings.Contains(stdout.String(), "password") || strings.Contains(stdout.String(), "jupyter_token") {
		t.Fatalf("secret leaked: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"ssh_host": "connect.example"`) {
		t.Fatalf("missing safe detail: %s", stdout.String())
	}
}

func TestPowerOnRequiresExplicitYes(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		writeEnvelope(writer, "null")
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	a := testApp(&stdout, &stderr, server.URL)
	if code := a.run([]string{"power-on", "pro-123456"}); code != 1 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if calls.Load() != 0 {
		t.Fatalf("API calls=%d, want 0", calls.Load())
	}
}

func TestPowerOnWithYes(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/dev/instance/pro/power_on" {
			http.NotFound(writer, request)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["instance_uuid"] != "pro-123456" || body["payload"] != "gpu" {
			t.Fatalf("unexpected body: %#v", body)
		}
		writeEnvelope(writer, "null")
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	a := testApp(&stdout, &stderr, server.URL)
	if code := a.run([]string{"power-on", "--yes", "pro-123456"}); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "power-on requested") {
		t.Fatalf("stdout=%s", stdout.String())
	}
}

func TestSaveImageRefusesRunningInstance(t *testing.T) {
	t.Parallel()
	var saveCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/v1/dev/instance/pro/status":
			writeEnvelope(writer, `"running"`)
		case "/api/v1/dev/instance/pro/image/save":
			saveCalls.Add(1)
			writeEnvelope(writer, `{"image_uuid":"image-test"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	a := testApp(&stdout, &stderr, server.URL)
	if code := a.run([]string{"save-image", "--name", "h3", "--yes", "pro-123456"}); code != 1 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if saveCalls.Load() != 0 {
		t.Fatalf("save calls=%d, want 0", saveCalls.Load())
	}
	if !strings.Contains(stderr.String(), "requires it to be stopped") {
		t.Fatalf("stderr=%s", stderr.String())
	}
}

func TestBalanceFormatsOfficialRawUnits(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/dev/wallet/balance" {
			http.NotFound(writer, request)
			return
		}
		writeEnvelope(writer, `{"assets":12345,"voucher_balance":678,"accumulate":90001}`)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	a := testApp(&stdout, &stderr, server.URL)
	if code := a.run([]string{"balance"}); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "¥12.345") || !strings.Contains(stdout.String(), "¥0.678") {
		t.Fatalf("stdout=%s", stdout.String())
	}
}

func TestTokenFileRequiresPrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission test")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("token-value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := loadToken(func(key string) string {
		if key == "AUTODL_TOKEN_FILE" {
			return path
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "require 0600") {
		t.Fatalf("err=%v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	token, err := loadToken(func(key string) string {
		if key == "AUTODL_TOKEN_FILE" {
			return path
		}
		return ""
	})
	if err != nil || token != "token-value" {
		t.Fatalf("token=%q err=%v", token, err)
	}
}

func testApp(stdout, stderr *bytes.Buffer, endpoint string) *app {
	values := map[string]string{
		"AUTODL_TOKEN":    "secret-token",
		"AUTODL_ENDPOINT": endpoint,
	}
	return &app{
		out: stdout, errOut: stderr,
		getenv: func(key string) string { return values[key] },
	}
}

func writeEnvelope(writer http.ResponseWriter, data string) {
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write([]byte(`{"code":"Success","data":` + data + `,"msg":""}`))
}
