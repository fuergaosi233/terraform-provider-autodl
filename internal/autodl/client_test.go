package autodl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSnapshotUsesGETBodyAndDropsSecrets(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", request.Method)
		}
		if got := request.Header.Get("Authorization"); got != "test-token" {
			t.Errorf("Authorization = %q", got)
		}
		var body map[string]string
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["instance_uuid"] != "pro-test" {
			t.Errorf("instance_uuid = %q", body["instance_uuid"])
		}
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":{"proxy_host":"connect.example","ssh_port":29009,"payg_price":1234,"service_6006_domain":"flow.example:8443","service_6008_domain":"metrics.example:8443","root_password":"must-not-enter-state","jupyter_token":"also-secret"},"msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-token", time.Second, time.Millisecond, 1)
	snapshot, err := client.Snapshot(context.Background(), "pro-test")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ProxyHost != "connect.example" || snapshot.SSHPort != 29009 || snapshot.PaygPrice != 1234 {
		t.Fatalf("unexpected snapshot: %#v", snapshot)
	}
	if snapshot.Service6006Domain != "flow.example:8443" || snapshot.Service6008Domain != "metrics.example:8443" {
		t.Fatalf("unexpected service domains: %#v", snapshot)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "token") {
		t.Fatalf("secret field leaked from snapshot model: %s", encoded)
	}
}

func TestSafeStatusRetries(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			writeJSON(writer, http.StatusServiceUnavailable, `{"code":"Busy","data":null,"msg":"retry"}`)
			return
		}
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":"running","msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 2)
	status, err := client.Status(context.Background(), "pro-test")
	if err != nil {
		t.Fatal(err)
	}
	if status != "running" || calls.Load() != 2 {
		t.Fatalf("status=%q calls=%d", status, calls.Load())
	}
}

func TestCreateIsNotRetried(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeJSON(writer, http.StatusServiceUnavailable, `{"code":"Busy","data":null,"msg":"ambiguous create"}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 5)
	_, err := client.Create(context.Background(), CreateRequest{GPUAmount: 2, GPUSpecUUID: "pro6000-p", ImageUUID: "image-test", CUDAVersionFrom: 128})
	if err == nil {
		t.Fatal("expected create failure")
	}
	if calls.Load() != 1 {
		t.Fatalf("create calls=%d, want 1", calls.Load())
	}
}

func TestPowerPayloadsAndRelease(t *testing.T) {
	t.Parallel()
	requests := make(chan map[string]any, 3)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		body["path"] = request.URL.Path
		requests <- body
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":null,"msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 0)
	ctx := context.Background()
	if err := client.PowerOn(ctx, "pro-test", "start-flowserve"); err != nil {
		t.Fatal(err)
	}
	if err := client.PowerOff(ctx, "pro-test"); err != nil {
		t.Fatal(err)
	}
	if err := client.Release(ctx, "pro-test"); err != nil {
		t.Fatal(err)
	}

	powerOn := <-requests
	if powerOn["payload"] != "gpu" || powerOn["start_command"] != "start-flowserve" {
		t.Fatalf("unexpected power_on payload: %#v", powerOn)
	}
	for range 2 {
		request := <-requests
		if request["instance_uuid"] != "pro-test" {
			t.Fatalf("unexpected instance payload: %#v", request)
		}
	}
}

func TestListInstancesPaginates(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != apiPrefix+"/list" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		var body map[string]int
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["page_size"] != 100 {
			t.Fatalf("page_size=%d", body["page_size"])
		}
		if body["page_index"] == 1 {
			writeJSON(writer, http.StatusOK, `{"code":"Success","data":{"list":[{"uuid":"pro-one","name":"first","status":"stopped","charge_type":"rent","req_gpu_amount":2,"gpu_spec_uuid":"pro6000-p"}],"page_index":1,"max_page":2,"result_total":2},"msg":""}`)
			return
		}
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":{"list":[{"uuid":"pro-two","name":"second","status":"running","charge_type":"payg","req_gpu_amount":2,"gpu_spec_uuid":"pro6000-p"}],"page_index":2,"max_page":2,"result_total":2},"msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 0)
	instances, err := client.ListInstances(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(instances) != 2 || instances[0].ChargeType != "rent" || instances[1].UUID != "pro-two" {
		t.Fatalf("unexpected instances: %#v", instances)
	}
}

func TestListPrivateImages(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != apiPrefix+"/image/private/list" {
			http.NotFound(writer, request)
			return
		}
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":{"list":[{"image_uuid":"image-h3","name":"h3-ready","status":"finished","image_size":123,"create_at":"2026-08-20"}],"page_index":1,"max_page":1,"result_total":1},"msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 0)
	images, err := client.ListPrivateImages(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 1 || images[0].UUID != "image-h3" || images[0].SizeBytes != 123 {
		t.Fatalf("unexpected images: %#v", images)
	}
}

func TestBalanceUsesRawMilliYuanFields(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/dev/wallet/balance" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":{"assets":12345,"accumulate":67890,"voucher_balance":2345},"msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 0)
	balance, err := client.Balance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if balance.Assets != 12345 || balance.Accumulate != 67890 || balance.VoucherBalance != 2345 {
		t.Fatalf("unexpected balance: %#v", balance)
	}
}

func TestSaveImageDoesNotRetry(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		if request.URL.Path != apiPrefix+"/image/save" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		var body map[string]string
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["instance_uuid"] != "pro-test" || body["image_name"] != "flowserve-h3" {
			t.Fatalf("unexpected image request: %#v", body)
		}
		writeJSON(writer, http.StatusOK, `{"code":"Success","data":{"image_uuid":"image-test"},"msg":""}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "token", time.Second, time.Millisecond, 5)
	imageID, err := client.SaveImage(context.Background(), "pro-test", "flowserve-h3")
	if err != nil {
		t.Fatal(err)
	}
	if imageID != "image-test" || calls.Load() != 1 {
		t.Fatalf("imageID=%q calls=%d", imageID, calls.Load())
	}
}

func writeJSON(writer http.ResponseWriter, status int, body string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write([]byte(body))
}
