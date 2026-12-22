package qovery

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/qovery/descriptions"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

// Ensure provider defined types fully satisfy terraform framework interfaces.
var _ datasource.DataSourceWithConfigure = &environmentNetworkIsolationStatusDataSource{}

type environmentNetworkIsolationStatusDataSource struct {
	service environment.NetworkIsolationStatusService
}

type environmentNetworkIsolationStatusDataSourceModel struct {
	EnvironmentId types.String `tfsdk:"environment_id"`
	Isolated      types.Bool   `tfsdk:"isolated"`
	State         types.String `tfsdk:"state"`
	Reason        types.String `tfsdk:"reason"`
}

func newEnvironmentNetworkIsolationStatusDataSource() datasource.DataSource {
	return &environmentNetworkIsolationStatusDataSource{}
}

func (d environmentNetworkIsolationStatusDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment_network_isolation_status"
}

func (d *environmentNetworkIsolationStatusDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	provider, ok := req.ProviderData.(*qProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *qProvider, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.service = provider.environmentNetworkIsolationStatusService
}

func (d environmentNetworkIsolationStatusDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: environmentNetworkIsolationStatusDescription,
		Attributes: map[string]schema.Attribute{
			"environment_id": schema.StringAttribute{
				MarkdownDescription: environmentIDDescription,
				Required:            true,
				Validators:          []validator.String{validators.NewUUIDValidator()},
			},
			"isolated": schema.BoolAttribute{
				MarkdownDescription: environmentNetworkIsolationStatusIsolatedDescription,
				Computed:            true,
			},
			"state": schema.StringAttribute{
				MarkdownDescription: descriptions.NewStringEnumDescription(environmentNetworkIsolationStatusStateDescription, clientEnumToStringArray(qovery.AllowedEnvironmentNetworkIsolationStateEnumEnumValues), nil),
				Computed:            true,
			},
			"reason": schema.StringAttribute{
				MarkdownDescription: descriptions.NewStringEnumDescription(environmentNetworkIsolationStatusReasonDescription, clientEnumToStringArray(qovery.AllowedEnvironmentNetworkIsolationReasonEnumEnumValues), nil),
				Computed:            true,
			},
		},
	}
}

// Read qovery environment network isolation status data source
func (d environmentNetworkIsolationStatusDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data environmentNetworkIsolationStatusDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	status, err := d.service.Get(ctx, data.EnvironmentId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error on environment network isolation status read", err.Error())
		return
	}

	state := environmentNetworkIsolationStatusDataSourceModel{
		EnvironmentId: data.EnvironmentId,
		Isolated:      types.BoolValue(status.Isolated),
		State:         types.StringValue(status.State),
		Reason:        types.StringPointerValue(status.Reason),
	}
	tflog.Trace(ctx, "read environment network isolation status", map[string]any{"environment_id": state.EnvironmentId.ValueString(), "state": status.State})

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
