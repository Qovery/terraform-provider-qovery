//go:build unit && !integration

package qovery

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"

	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
)

const (
	testMemberRoleA = "01234567-8901-2345-6789-012345678901"
	testMemberRoleB = "11234567-8901-2345-6789-012345678901"
)

func roleSet(ids ...string) types.Set {
	elements := make([]attr.Value, 0, len(ids))
	for _, id := range ids {
		elements = append(elements, types.StringValue(id))
	}
	return types.SetValueMust(types.StringType, elements)
}

func TestOrganizationMember_roleIDs(t *testing.T) {
	t.Parallel()

	nullSet := types.SetNull(types.StringType)

	t.Run("from role_id", func(t *testing.T) {
		t.Parallel()
		m := OrganizationMember{RoleId: types.StringValue(testMemberRoleA), RoleIds: nullSet}
		assert.Equal(t, []string{testMemberRoleA}, m.roleIDs())
	})

	t.Run("from role_ids", func(t *testing.T) {
		t.Parallel()
		m := OrganizationMember{RoleId: types.StringNull(), RoleIds: roleSet(testMemberRoleA, testMemberRoleB)}
		assert.ElementsMatch(t, []string{testMemberRoleA, testMemberRoleB}, m.roleIDs())
	})

	t.Run("none", func(t *testing.T) {
		t.Parallel()
		m := OrganizationMember{RoleId: types.StringNull(), RoleIds: nullSet}
		assert.Empty(t, m.roleIDs())
	})
}

func TestOrganizationMember_sameRolesAs(t *testing.T) {
	t.Parallel()

	nullSet := types.SetNull(types.StringType)
	withRoleID := func(id string) OrganizationMember {
		return OrganizationMember{RoleId: types.StringValue(id), RoleIds: nullSet}
	}
	withRoleIDs := func(ids ...string) OrganizationMember {
		return OrganizationMember{RoleId: types.StringNull(), RoleIds: roleSet(ids...)}
	}

	assert.True(t, withRoleID(testMemberRoleA).sameRolesAs(withRoleIDs(testMemberRoleA)), "role_id to role_ids")
	assert.True(t, withRoleIDs(testMemberRoleA).sameRolesAs(withRoleID(testMemberRoleA)), "role_ids to role_id")
	assert.True(t, withRoleIDs(testMemberRoleA, testMemberRoleB).sameRolesAs(withRoleIDs(testMemberRoleB, testMemberRoleA)), "order does not matter")
	assert.False(t, withRoleID(testMemberRoleA).sameRolesAs(withRoleID(testMemberRoleB)), "another role")
	assert.False(t, withRoleID(testMemberRoleA).sameRolesAs(withRoleIDs(testMemberRoleA, testMemberRoleB)), "an extra role")
}

func TestOrganizationMember_keepsRolesWith(t *testing.T) {
	t.Parallel()

	nullSet := types.SetNull(types.StringType)
	state := func(status string, viaRoleIDs bool, ids ...string) OrganizationMember {
		m := OrganizationMember{InvitationStatus: types.StringValue(status), RoleId: types.StringValue(ids[0]), RoleIds: nullSet}
		if viaRoleIDs {
			m.RoleId = types.StringNull()
			m.RoleIds = roleSet(ids...)
		}
		return m
	}
	plan := OrganizationMember{RoleId: types.StringNull(), RoleIds: roleSet(testMemberRoleA)}

	t.Run("pending invitation read through role_id", func(t *testing.T) {
		t.Parallel()
		assert.True(t, state(member.StatusPending, false, testMemberRoleA).keepsRolesWith(plan))
	})

	t.Run("accepted member read through role_ids", func(t *testing.T) {
		t.Parallel()
		assert.True(t, state(member.StatusAccepted, true, testMemberRoleA).keepsRolesWith(plan))
		assert.False(t, state(member.StatusAccepted, true, testMemberRoleA, testMemberRoleB).keepsRolesWith(plan))
	})

	t.Run("accepted member read through role_id: its other roles are unknown", func(t *testing.T) {
		t.Parallel()
		assert.False(t, state(member.StatusAccepted, false, testMemberRoleA).keepsRolesWith(plan))
	})

	t.Run("another role", func(t *testing.T) {
		t.Parallel()
		assert.False(t, state(member.StatusPending, false, testMemberRoleB).keepsRolesWith(plan))
	})
}

func TestOrganizationMember_toInviteRequest(t *testing.T) {
	t.Parallel()

	nullSet := types.SetNull(types.StringType)

	t.Run("single role_id", func(t *testing.T) {
		t.Parallel()
		m := OrganizationMember{Email: types.StringValue("dev@company.com"), RoleId: types.StringValue(testMemberRoleA), RoleIds: nullSet}
		req, err := m.toInviteRequest()
		assert.NoError(t, err)
		assert.Equal(t, member.InviteRequest{Email: "dev@company.com", RoleID: testMemberRoleA}, req)
	})

	t.Run("single role in role_ids", func(t *testing.T) {
		t.Parallel()
		m := OrganizationMember{Email: types.StringValue("dev@company.com"), RoleId: types.StringNull(), RoleIds: roleSet(testMemberRoleA)}
		req, err := m.toInviteRequest()
		assert.NoError(t, err)
		assert.Equal(t, testMemberRoleA, req.RoleID)
	})

	t.Run("several roles are rejected", func(t *testing.T) {
		t.Parallel()
		m := OrganizationMember{Email: types.StringValue("dev@company.com"), RoleId: types.StringNull(), RoleIds: roleSet(testMemberRoleA, testMemberRoleB)}
		_, err := m.toInviteRequest()
		assert.ErrorIs(t, err, member.ErrMultipleRolesOnInvitation)
	})
}

func TestConvertDomainMemberToOrganizationMember_roleFields(t *testing.T) {
	t.Parallel()

	roleA := testMemberRoleA
	domainMember := member.Member{
		ID:               "github|12345",
		OrganizationID:   uuid.MustParse("01234567-8901-2345-6789-012345678901"),
		Email:            "Dev@Company.com",
		RoleID:           &roleA,
		RoleIDs:          []string{testMemberRoleA, testMemberRoleB},
		InvitationStatus: member.StatusAccepted,
	}
	email := types.StringValue("dev@company.com")

	t.Run("role_id config keeps role_ids null", func(t *testing.T) {
		t.Parallel()
		res := convertDomainMemberToOrganizationMember(domainMember, email, true, false)
		assert.Equal(t, types.StringValue(testMemberRoleA), res.RoleId)
		assert.True(t, res.RoleIds.IsNull())
		assert.Equal(t, email, res.Email)
	})

	t.Run("role_ids config keeps role_id null", func(t *testing.T) {
		t.Parallel()
		res := convertDomainMemberToOrganizationMember(domainMember, email, false, true)
		assert.True(t, res.RoleId.IsNull())
		assert.True(t, res.RoleIds.Equal(roleSet(testMemberRoleA, testMemberRoleB)))
	})

	t.Run("data source fills both", func(t *testing.T) {
		t.Parallel()
		res := convertDomainMemberToOrganizationMember(domainMember, email, true, true)
		assert.Equal(t, types.StringValue(testMemberRoleA), res.RoleId)
		assert.True(t, res.RoleIds.Equal(roleSet(testMemberRoleA, testMemberRoleB)))
	})
}

func TestOrganizationMember_roleFieldsInUse(t *testing.T) {
	t.Parallel()

	withRoleID, withRoleIDs := OrganizationMember{RoleId: types.StringValue(testMemberRoleA)}.roleFieldsInUse()
	assert.True(t, withRoleID)
	assert.False(t, withRoleIDs)

	// role_ids config, and import (neither set): role_ids is the attribute filled.
	withRoleID, withRoleIDs = OrganizationMember{RoleId: types.StringNull()}.roleFieldsInUse()
	assert.False(t, withRoleID)
	assert.True(t, withRoleIDs)
}
