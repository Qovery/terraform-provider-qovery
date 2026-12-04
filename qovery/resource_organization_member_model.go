package qovery

import (
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
)

type OrganizationMember struct {
	ID               types.String `tfsdk:"id"`
	OrganizationId   types.String `tfsdk:"organization_id"`
	Email            types.String `tfsdk:"email"`
	RoleId           types.String `tfsdk:"role_id"`
	RoleIds          types.Set    `tfsdk:"role_ids"`
	UserId           types.String `tfsdk:"user_id"`
	InvitationStatus types.String `tfsdk:"invitation_status"`
}

// roleIDs returns the roles of the config, whichever of role_id and role_ids it sets.
func (m OrganizationMember) roleIDs() []string {
	if !m.RoleIds.IsNull() && !m.RoleIds.IsUnknown() {
		return ToStringArrayFromSet(m.RoleIds)
	}
	if !m.RoleId.IsNull() && !m.RoleId.IsUnknown() {
		return []string{ToString(m.RoleId)}
	}
	return nil
}

// sameRolesAs tells whether both members hold the same roles, whichever attribute sets them.
func (m OrganizationMember) sameRolesAs(other OrganizationMember) bool {
	mine, theirs := m.roleIDs(), other.roleIDs()
	slices.Sort(mine)
	slices.Sort(theirs)
	return slices.Equal(mine, theirs)
}

// keepsRolesWith tells whether moving from this state to the plan leaves the roles of the member
// as they are, so nothing needs to be sent. The state only knows every role of the member when
// it was read through role_ids: through role_id it holds the first role, so the other roles of an
// accepted member are unknown and the plan has to replace them. A pending invitation carries a
// single role, which role_id reports in full.
func (m OrganizationMember) keepsRolesWith(plan OrganizationMember) bool {
	rolesKnown := !m.RoleIds.IsNull() || m.InvitationStatus.ValueString() != member.StatusAccepted
	return rolesKnown && m.sameRolesAs(plan)
}

// roleFieldsInUse tells which role attributes the config owns. The two are mutually exclusive:
// the one the config does not set stays null in the state. With neither set (import), role_ids
// is the one filled, as it can hold every role of the member.
func (m OrganizationMember) roleFieldsInUse() (withRoleID bool, withRoleIDs bool) {
	withRoleID = !m.RoleId.IsNull()
	return withRoleID, !withRoleID
}

// toInviteRequest builds the invitation: it carries a single role, so several roles in
// role_ids are rejected until the invitation is accepted.
func (m OrganizationMember) toInviteRequest() (member.InviteRequest, error) {
	roleIDs := m.roleIDs()
	if len(roleIDs) > 1 {
		return member.InviteRequest{}, member.ErrMultipleRolesOnInvitation
	}
	request := member.InviteRequest{Email: ToString(m.Email)}
	if len(roleIDs) == 1 {
		request.RoleID = roleIDs[0]
	}
	return request, nil
}

func (m OrganizationMember) toUpdateRoleRequest() member.UpdateRoleRequest {
	return member.UpdateRoleRequest{
		RoleIDs: m.roleIDs(),
	}
}

// convertDomainMemberToOrganizationMember converts a domain member into its terraform model.
// email is the config-owned lookup key, so configEmail (always known at every call site) is
// preserved instead of the API-returned value: once an invitation is accepted the email comes
// from Auth0, which normalizes its casing, and letting that diverge from config would trigger a
// perpetual (destructive) replace via the RequiresReplaceIfKnownChange plan modifier.
//
// withRoleID and withRoleIDs select the role attributes to fill from the API. A resource fills
// only the one its config sets (a value in the other would differ from the null in the plan),
// a data source fills both. With role_id, the first role of the member is reported: roles
// added to the member outside Terraform are only visible with role_ids.
func convertDomainMemberToOrganizationMember(m member.Member, configEmail types.String, withRoleID bool, withRoleIDs bool) OrganizationMember {
	roleID := types.StringNull()
	if withRoleID {
		roleID = FromStringPointer(m.RoleID)
	}
	roleIDs := types.SetNull(types.StringType)
	if withRoleIDs {
		roleIDs = FromStringSet(m.RoleIDs)
	}

	return OrganizationMember{
		ID:               FromString(m.ID),
		OrganizationId:   FromString(m.OrganizationID.String()),
		Email:            configEmail,
		RoleId:           roleID,
		RoleIds:          roleIDs,
		UserId:           FromStringPointer(m.UserID),
		InvitationStatus: FromString(m.InvitationStatus),
	}
}
