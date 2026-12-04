package qovery

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
)

// Ensure provider defined types fully satisfy terraform framework interfaces.
var _ datasource.DataSourceWithConfigure = &organizationMemberDataSource{}

type organizationMemberDataSource struct {
	service member.Service
}

func newOrganizationMemberDataSource() datasource.DataSource {
	return &organizationMemberDataSource{}
}

func (d organizationMemberDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_member"
}

func (d *organizationMemberDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.service = provider.organizationMemberService
}

func (d organizationMemberDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads an existing member or pending invitation of a Qovery organization, found by `email`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: organizationMemberIDDescription,
				Computed:            true,
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: organizationIDDescription,
				Required:            true,
			},
			"email": schema.StringAttribute{
				MarkdownDescription: organizationMemberEmailDescription,
				Required:            true,
			},
			"role_id": schema.StringAttribute{
				MarkdownDescription: organizationMemberRoleIDDescription + " When the member has several roles, the first one: `role_ids` lists them all.",
				Computed:            true,
			},
			"role_ids": schema.SetAttribute{
				MarkdownDescription: organizationMemberRoleIDsDescription,
				ElementType:         types.StringType,
				Computed:            true,
			},
			"user_id": schema.StringAttribute{
				MarkdownDescription: organizationMemberUserIDDescription,
				Computed:            true,
			},
			"invitation_status": schema.StringAttribute{
				MarkdownDescription: organizationMemberStatusDescription,
				Computed:            true,
			},
		},
	}
}

// Read qovery organization member data source
func (d organizationMemberDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	// Get current state
	var data OrganizationMember
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get member from API
	domainMember, err := d.service.Get(ctx, data.OrganizationId.ValueString(), data.Email.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error on organization member read", err.Error())
		return
	}

	state := convertDomainMemberToOrganizationMember(*domainMember, data.Email, true, true)
	tflog.Trace(ctx, "read organization member", map[string]any{"organization_member_id": state.ID.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
