package provider

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	providerschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fuergaosi233/terraform-provider-autodl/internal/autodl"
)

const defaultEndpoint = "https://api.autodl.com"

type autodlProvider struct{ version string }

type providerModel struct {
	Token                   types.String `tfsdk:"token"`
	Endpoint                types.String `tfsdk:"endpoint"`
	RequestTimeoutSeconds   types.Int64  `tfsdk:"request_timeout_seconds"`
	OperationTimeoutSeconds types.Int64  `tfsdk:"operation_timeout_seconds"`
	PollIntervalSeconds     types.Int64  `tfsdk:"poll_interval_seconds"`
	MaxRetries              types.Int64  `tfsdk:"max_retries"`
}

type configuredClient struct {
	API              *autodl.Client
	OperationTimeout time.Duration
	PollInterval     time.Duration
}

func New(version string) func() provider.Provider {
	return func() provider.Provider { return &autodlProvider{version: version} }
}

func (p *autodlProvider) Metadata(_ context.Context, _ provider.MetadataRequest, response *provider.MetadataResponse) {
	response.TypeName = "autodl"
	response.Version = p.version
}

func (p *autodlProvider) Schema(_ context.Context, _ provider.SchemaRequest, response *provider.SchemaResponse) {
	response.Schema = providerschema.Schema{Attributes: map[string]providerschema.Attribute{
		"token": providerschema.StringAttribute{
			Optional: true, Sensitive: true,
			Description: "AutoDL developer token. Prefer AUTODL_TOKEN; never commit it.",
		},
		"endpoint": providerschema.StringAttribute{
			Optional: true, Description: "AutoDL API base URL. Defaults to https://api.autodl.com.",
		},
		"request_timeout_seconds": providerschema.Int64Attribute{
			Optional: true, Description: "Timeout for one HTTP request (default 30).",
			Validators: []validator.Int64{int64validator.Between(1, 600)},
		},
		"operation_timeout_seconds": providerschema.Int64Attribute{
			Optional: true, Description: "Timeout for create, state changes, and release polling (default 1800).",
			Validators: []validator.Int64{int64validator.Between(30, 7200)},
		},
		"poll_interval_seconds": providerschema.Int64Attribute{
			Optional: true, Description: "Polling interval for instance state (default 5).",
			Validators: []validator.Int64{int64validator.Between(1, 60)},
		},
		"max_retries": providerschema.Int64Attribute{
			Optional: true, Description: "Retries for safe/idempotent API calls (default 4). Create is never retried.",
			Validators: []validator.Int64{int64validator.Between(0, 10)},
		},
	}}
}

func (p *autodlProvider) Configure(ctx context.Context, request provider.ConfigureRequest, response *provider.ConfigureResponse) {
	var config providerModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	token := stringValue(config.Token, os.Getenv("AUTODL_TOKEN"))
	if token == "" {
		response.Diagnostics.AddError("Missing AutoDL token", "Set AUTODL_TOKEN or the sensitive provider token attribute.")
		return
	}
	endpoint := stringValue(config.Endpoint, defaultEndpoint)
	requestTimeout := durationValue(config.RequestTimeoutSeconds, 30)
	operationTimeout := durationValue(config.OperationTimeoutSeconds, 1800)
	pollInterval := durationValue(config.PollIntervalSeconds, 5)
	maxRetries := int64Value(config.MaxRetries, 4)

	client := &configuredClient{
		API:              autodl.NewClient(endpoint, token, requestTimeout, time.Second, int(maxRetries)),
		OperationTimeout: operationTimeout,
		PollInterval:     pollInterval,
	}
	response.DataSourceData = client
	response.ResourceData = client
}

func (p *autodlProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{NewProInstanceResource}
}

func (p *autodlProvider) DataSources(_ context.Context) []func() datasource.DataSource { return nil }

func stringValue(value types.String, fallback string) string {
	if value.IsNull() || value.IsUnknown() {
		return fallback
	}
	return value.ValueString()
}

func int64Value(value types.Int64, fallback int64) int64 {
	if value.IsNull() || value.IsUnknown() {
		return fallback
	}
	return value.ValueInt64()
}

func durationValue(value types.Int64, fallback int64) time.Duration {
	return time.Duration(int64Value(value, fallback)) * time.Second
}

func unexpectedClientDiagnostic(actual any) diag.Diagnostic {
	return diag.NewErrorDiagnostic("Unexpected provider configuration", fmt.Sprintf("Expected configured AutoDL client, got %T", actual))
}

var _ provider.Provider = (*autodlProvider)(nil)
