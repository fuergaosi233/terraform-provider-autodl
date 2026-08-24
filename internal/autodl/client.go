package autodl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const apiPrefix = "/api/v1/dev/instance/pro"

type Client struct {
	endpoint     string
	token        string
	httpClient   *http.Client
	maxRetries   int
	retryBackoff time.Duration
}

type CreateRequest struct {
	DataCenterList     []string `json:"data_center_list,omitempty"`
	GPUAmount          int64    `json:"req_gpu_amount"`
	ExpandSystemDiskGB int64    `json:"expand_system_disk_by_gb"`
	GPUSpecUUID        string   `json:"gpu_spec_uuid"`
	ImageUUID          string   `json:"image_uuid"`
	CUDAVersionFrom    int64    `json:"cuda_v_from"`
	InstanceName       string   `json:"instance_name,omitempty"`
	StartCommand       string   `json:"start_command,omitempty"`
}

type Snapshot struct {
	RegionSign        string `json:"region_sign"`
	PaygPrice         int64  `json:"payg_price"`
	OriginPayPrice    int64  `json:"origin_pay_price"`
	GPUAliasName      string `json:"snapshot_gpu_alias_name"`
	ProxyHost         string `json:"proxy_host"`
	SSHPort           int64  `json:"ssh_port"`
	Service6006Domain string `json:"service_6006_domain"`
	Service6008Domain string `json:"service_6008_domain"`
}

type NullableTime struct {
	Time  string `json:"Time"`
	Valid bool   `json:"Valid"`
}

type InstanceSummary struct {
	UUID        string       `json:"uuid"`
	Name        string       `json:"name"`
	Status      string       `json:"status"`
	ChargeType  string       `json:"charge_type"`
	GPUAmount   int64        `json:"req_gpu_amount"`
	GPUSpecUUID string       `json:"gpu_spec_uuid"`
	RegionName  string       `json:"region_name"`
	CreatedAt   string       `json:"created_at"`
	ExpiredAt   NullableTime `json:"expired_at"`
}

type PrivateImage struct {
	UUID      string `json:"image_uuid"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	SizeBytes int64  `json:"image_size"`
	CreatedAt string `json:"create_at"`
}

type WalletBalance struct {
	Assets         int64 `json:"assets"`
	Accumulate     int64 `json:"accumulate"`
	VoucherBalance int64 `json:"voucher_balance"`
}

type SaveImageResult struct {
	ImageUUID string `json:"image_uuid"`
}

type APIError struct {
	HTTPStatus int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("AutoDL API error (http=%d code=%q): %s", e.HTTPStatus, e.Code, e.Message)
}

func (e *APIError) NotFound() bool {
	value := strings.ToLower(e.Code + " " + e.Message)
	return e.HTTPStatus == http.StatusNotFound || strings.Contains(value, "not found") ||
		strings.Contains(value, "not_found") || strings.Contains(value, "notfound") ||
		strings.Contains(value, "not exist") || strings.Contains(value, "不存在")
}

func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.NotFound()
}

func NewClient(endpoint, token string, requestTimeout, retryBackoff time.Duration, maxRetries int) *Client {
	return &Client{
		endpoint:     strings.TrimRight(endpoint, "/"),
		token:        token,
		httpClient:   &http.Client{Timeout: requestTimeout},
		maxRetries:   maxRetries,
		retryBackoff: retryBackoff,
	}
}

func (c *Client) Create(ctx context.Context, request CreateRequest) (string, error) {
	var id string
	// AutoDL documents no idempotency key. Never retry an ambiguous create: a
	// retry could create and bill a second instance.
	err := c.call(ctx, http.MethodPost, apiPrefix+"/create", request, &id, false)
	return id, err
}

func (c *Client) Snapshot(ctx context.Context, id string) (Snapshot, error) {
	var snapshot Snapshot
	err := c.call(ctx, http.MethodGet, apiPrefix+"/snapshot", instanceRequest(id), &snapshot, true)
	return snapshot, err
}

func (c *Client) Status(ctx context.Context, id string) (string, error) {
	var status string
	err := c.call(ctx, http.MethodGet, apiPrefix+"/status", instanceRequest(id), &status, true)
	return status, err
}

func (c *Client) ListInstances(ctx context.Context) ([]InstanceSummary, error) {
	return listPages[InstanceSummary](ctx, c, apiPrefix+"/list")
}

func (c *Client) ListPrivateImages(ctx context.Context) ([]PrivateImage, error) {
	return listPages[PrivateImage](ctx, c, apiPrefix+"/image/private/list")
}

func (c *Client) Balance(ctx context.Context) (WalletBalance, error) {
	var balance WalletBalance
	err := c.call(ctx, http.MethodPost, "/api/v1/dev/wallet/balance", struct{}{}, &balance, true)
	return balance, err
}

func (c *Client) SaveImage(ctx context.Context, id, name string) (string, error) {
	var result SaveImageResult
	err := c.call(
		ctx,
		http.MethodPost,
		apiPrefix+"/image/save",
		map[string]string{"instance_uuid": id, "image_name": name},
		&result,
		false,
	)
	return result.ImageUUID, err
}

func (c *Client) PowerOn(ctx context.Context, id, startCommand string) error {
	body := map[string]any{"instance_uuid": id, "payload": "gpu"}
	if startCommand != "" {
		body["start_command"] = startCommand
	}
	return c.call(ctx, http.MethodPost, apiPrefix+"/power_on", body, nil, true)
}

func (c *Client) PowerOff(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, apiPrefix+"/power_off", instanceRequest(id), nil, true)
}

func (c *Client) Release(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, apiPrefix+"/release", instanceRequest(id), nil, true)
}

func instanceRequest(id string) map[string]string {
	return map[string]string{"instance_uuid": id}
}

type envelope struct {
	Code      string          `json:"code"`
	Data      json.RawMessage `json:"data"`
	Message   string          `json:"msg"`
	RequestID string          `json:"request_id"`
}

type page[T any] struct {
	List        []T `json:"list"`
	PageIndex   int `json:"page_index"`
	MaxPage     int `json:"max_page"`
	ResultTotal int `json:"result_total"`
}

func listPages[T any](ctx context.Context, client *Client, path string) ([]T, error) {
	const pageSize = 100
	items := make([]T, 0)
	for pageIndex := 1; ; pageIndex++ {
		var current page[T]
		err := client.call(
			ctx,
			http.MethodPost,
			path,
			map[string]int{"page_index": pageIndex, "page_size": pageSize},
			&current,
			true,
		)
		if err != nil {
			return nil, err
		}
		items = append(items, current.List...)
		if current.MaxPage <= pageIndex || len(current.List) == 0 {
			return items, nil
		}
	}
}

func (c *Client) call(ctx context.Context, method, path string, requestBody, result any, retry bool) error {
	payload, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("encode AutoDL request: %w", err)
	}

	attempts := 1
	if retry {
		attempts += c.maxRetries
	}
	for attempt := 0; attempt < attempts; attempt++ {
		err = c.callOnce(ctx, method, path, payload, result)
		if err == nil || !retryable(err) || attempt+1 == attempts {
			return err
		}
		delay := c.retryBackoff << attempt
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return err
}

func (c *Client) callOnce(ctx context.Context, method, path string, payload []byte, result any) error {
	request, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build AutoDL request: %w", err)
	}
	request.Header.Set("Authorization", c.token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send AutoDL request: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("read AutoDL response: %w", err)
	}

	var responseEnvelope envelope
	if err := json.Unmarshal(body, &responseEnvelope); err != nil {
		return &APIError{HTTPStatus: response.StatusCode, Message: "invalid JSON response"}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || !strings.EqualFold(responseEnvelope.Code, "Success") {
		return &APIError{HTTPStatus: response.StatusCode, Code: responseEnvelope.Code, Message: responseEnvelope.Message}
	}
	if result == nil || len(responseEnvelope.Data) == 0 || bytes.Equal(responseEnvelope.Data, []byte("null")) {
		return nil
	}
	if err := json.Unmarshal(responseEnvelope.Data, result); err != nil {
		return fmt.Errorf("decode AutoDL response data: %w", err)
	}
	return nil
}

func retryable(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.HTTPStatus == http.StatusTooManyRequests || apiErr.HTTPStatus >= 500
	}
	return strings.Contains(err.Error(), "send AutoDL request")
}
