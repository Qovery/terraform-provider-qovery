package qovery

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

// Ensure provider defined types fully satisfy terraform framework interfaces.
var (
	_ resource.ResourceWithConfigure        = &organizationMemberResource{}
	_ resource.ResourceWithImportState      = organizationMemberResource{}
	_ resource.ResourceWithConfigValidators = organizationMemberResource{}
	_ resource.ResourceWithModifyPlan       = organizationMemberResource{}
)

type organizationMemberResource struct {
	service member.Service
}

func newOrganizationMemberResource() resource.Resource {
	return &organizationMemberResource{}
}

func (r organizationMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_member"
}

func (r *organizationMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	provider, ok := req.ProviderData.(*qProvider)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *qProvider, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.service = provider.organizationMemberService
}

func (r organizationMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a member of a Qovery organization: Terraform invites the email, and the invitee becomes a member once they accept the invitation.\n\n" +
			"~> **Note:** The invitee must accept with the invited email address, otherwise Terraform loses track of the membership.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: organizationMemberIDDescription,
				Computed:            true,
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: organizationIDDescription + recreatesOnChange("member"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					RequiresReplaceIfKnownChange(),
				},
				Validators: []validator.String{validators.NewUUIDValidator()},
			},
			"email": schema.StringAttribute{
				MarkdownDescription: organizationMemberEmailDescription + recreatesOnChange("member"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					RequiresReplaceIfKnownChange(),
				},
			},
			"role_id": schema.StringAttribute{
				MarkdownDescription: organizationMemberRoleIDDescription + " Changing it on a pending invitation re-sends the invitation, which changes `id`. Exactly one of `role_id` and `role_ids` is required. " +
					"With `role_id` the member holds this single role, and roles added outside Terraform are not reported: use `role_ids` to track them.",
				Optional:   true,
				Validators: []validator.String{validators.NewUUIDValidator()},
			},
			"role_ids": schema.SetAttribute{
				MarkdownDescription: organizationMemberRoleIDsDescription + " Exactly one of `role_id` and `role_ids` is required. " +
					"A pending invitation carries a single role: give several roles once the invitation is accepted. Changing the role of a pending invitation re-sends it, which changes `id`.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, member.MaxMemberRoles),
					validators.NewUUIDValidator(),
				},
			},
			"user_id": schema.StringAttribute{
				MarkdownDescription: organizationMemberUserIDDescription,
				Computed:            true,
			},
			"invitation_status": schema.StringAttribute{
				MarkdownDescription: organizationMemberStatusDescription + " To re-send an expired invitation, replace the resource with `terraform apply -replace`.",
				Computed:            true,
			},
		},
	}
}

// ConfigValidators requires exactly one of the role attributes.
func (r organizationMemberResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("role_id"),
			path.MatchRoot("role_ids"),
		),
	}
}

// ModifyPlan rejects several roles on a member that has not accepted its invitation yet: the
// invitation API carries a single role, so the plan would fail at apply.
func (r organizationMemberResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy
	}

	var plan OrganizationMember
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || len(plan.roleIDs()) <= 1 {
		return
	}

	pending := true // a new member is invited first
	if !req.State.Raw.IsNull() {
		var state OrganizationMember
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		pending = state.InvitationStatus.ValueString() != member.StatusAccepted
	}
	if pending {
		resp.Diagnostics.AddAttributeError(path.Root("role_ids"), "Several roles on a pending invitation", member.ErrMultipleRolesOnInvitation.Error())
	}
}

// Create qovery organization member resource
func (r organizationMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan OrganizationMember
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Invite the member
	inviteRequest, err := plan.toInviteRequest()
	if err != nil {
		resp.Diagnostics.AddError("Error on organization member create", err.Error())
		return
	}
	domainMember, err := r.service.Create(ctx, plan.OrganizationId.ValueString(), inviteRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error on organization member create", err.Error())
		return
	}

	// Initialize state values
	withRoleID, withRoleIDs := plan.roleFieldsInUse()
	state := convertDomainMemberToOrganizationMember(*domainMember, plan.Email, withRoleID, withRoleIDs)
	tflog.Trace(ctx, "created organization member", map[string]any{"organization_member_id": state.ID.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Read qovery organization member resource
func (r organizationMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state OrganizationMember
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get member from the API
	domainMember, err := r.service.Get(ctx, state.OrganizationId.ValueString(), state.Email.ValueString())
	if handleDomainReadNotFound(ctx, resp, err, "Error on organization member read") {
		return
	}

	withRoleID, withRoleIDs := state.roleFieldsInUse()
	state = convertDomainMemberToOrganizationMember(*domainMember, state.Email, withRoleID, withRoleIDs)
	tflog.Trace(ctx, "read organization member", map[string]any{"organization_member_id": state.ID.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update qovery organization member resource
func (r organizationMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Get plan and current state
	var plan, state OrganizationMember
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only the attribute holding the roles changes (role_id to role_ids, or back; also the first
	// plan after an import, which fills role_ids whatever the config uses): the member keeps its
	// roles, so nothing is sent. An update would re-send a pending invitation, which changes id.
	if state.keepsRolesWith(plan) {
		state.RoleId = plan.RoleId
		state.RoleIds = plan.RoleIds
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		return
	}

	// Update the member role
	domainMember, err := r.service.Update(ctx, state.OrganizationId.ValueString(), state.Email.ValueString(), plan.toUpdateRoleRequest())
	if err != nil {
		resp.Diagnostics.AddError("Error on organization member update", err.Error())
		return
	}

	withRoleID, withRoleIDs := plan.roleFieldsInUse()
	state = convertDomainMemberToOrganizationMember(*domainMember, plan.Email, withRoleID, withRoleIDs)
	tflog.Trace(ctx, "updated organization member", map[string]any{"organization_member_id": state.ID.ValueString()})

	// Set state
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Delete qovery organization member resource
func (r organizationMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Get current state
	var state OrganizationMember
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Delete member (cancels the invitation when still pending)
	err := r.service.Delete(ctx, state.OrganizationId.ValueString(), state.Email.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error on organization member delete", err.Error())
		return
	}

	tflog.Trace(ctx, "deleted organization member", map[string]any{"organization_member_id": state.ID.ValueString()})

	// Remove member from state
	resp.State.RemoveResource(ctx)
}

// ImportState imports a qovery organization member using its organization id and email.
func (r organizationMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	idParts := strings.Split(req.ID, ",")

	if len(idParts) != 2 || idParts[0] == "" || idParts[1] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier with format: organization_id,email. Got: %q", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), idParts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("email"), idParts[1])...)
}
