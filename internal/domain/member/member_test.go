//go:build unit && !integration

package member_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/qovery/terraform-provider-qovery/internal/domain/member"
)

func TestInviteRequestValidate(t *testing.T) {
	t.Parallel()

	validRequest := func() member.InviteRequest {
		return member.InviteRequest{
			Email:  "dev@company.com",
			RoleID: "01234567-8901-2345-6789-012345678901",
		}
	}

	testCases := []struct {
		TestName    string
		Mutate      func(r *member.InviteRequest)
		ExpectedErr string
	}{
		{
			TestName: "success",
			Mutate:   func(r *member.InviteRequest) {},
		},
		{
			TestName:    "error_empty_email",
			Mutate:      func(r *member.InviteRequest) { r.Email = "" },
			ExpectedErr: member.ErrInvalidInviteRequest.Error(),
		},
		{
			TestName:    "error_malformed_email",
			Mutate:      func(r *member.InviteRequest) { r.Email = "not-an-email" },
			ExpectedErr: member.ErrInvalidInviteRequest.Error(),
		},
		{
			TestName:    "error_empty_role_id",
			Mutate:      func(r *member.InviteRequest) { r.RoleID = "" },
			ExpectedErr: member.ErrInvalidInviteRequest.Error(),
		},
		{
			TestName:    "error_malformed_role_id",
			Mutate:      func(r *member.InviteRequest) { r.RoleID = "not-a-uuid" },
			ExpectedErr: member.ErrInvalidInviteRequest.Error(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			request := validRequest()
			tc.Mutate(&request)
			err := request.Validate()
			if tc.ExpectedErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.ExpectedErr)
		})
	}
}

func TestUpdateRoleRequestValidate(t *testing.T) {
	t.Parallel()

	const (
		roleA = "01234567-8901-2345-6789-012345678901"
		roleB = "11234567-8901-2345-6789-012345678901"
	)

	manyRoles := func(n int) []string {
		roles := make([]string, 0, n)
		for i := 0; i < n; i++ {
			roles = append(roles, fmt.Sprintf("%08d-8901-2345-6789-012345678901", i))
		}
		return roles
	}

	testCases := []struct {
		TestName    string
		RoleIDs     []string
		ExpectedErr string
	}{
		{TestName: "success_one_role", RoleIDs: []string{roleA}},
		{TestName: "success_several_roles", RoleIDs: []string{roleA, roleB}},
		{TestName: "success_max_roles", RoleIDs: manyRoles(member.MaxMemberRoles)},
		{TestName: "error_nil_role_ids", RoleIDs: nil, ExpectedErr: member.ErrInvalidUpdateRoleRequest.Error()},
		{TestName: "error_empty_role_ids", RoleIDs: []string{}, ExpectedErr: member.ErrInvalidUpdateRoleRequest.Error()},
		{TestName: "error_too_many_roles", RoleIDs: manyRoles(member.MaxMemberRoles + 1), ExpectedErr: member.ErrInvalidUpdateRoleRequest.Error()},
		{TestName: "error_duplicate_role_ids", RoleIDs: []string{roleA, roleA}, ExpectedErr: member.ErrInvalidUpdateRoleRequest.Error()},
		{TestName: "error_empty_role_id", RoleIDs: []string{""}, ExpectedErr: member.ErrInvalidUpdateRoleRequest.Error()},
		{TestName: "error_malformed_role_id", RoleIDs: []string{roleA, "not-a-uuid"}, ExpectedErr: member.ErrInvalidUpdateRoleRequest.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			err := member.UpdateRoleRequest{RoleIDs: tc.RoleIDs}.Validate()
			if tc.ExpectedErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.ExpectedErr)
		})
	}
}

func TestValidateEmail(t *testing.T) {
	t.Parallel()

	assert.NoError(t, member.ValidateEmail("dev@company.com"))
	assert.ErrorContains(t, member.ValidateEmail(""), member.ErrInvalidEmailParam.Error())
	assert.ErrorContains(t, member.ValidateEmail("nope"), member.ErrInvalidEmailParam.Error())
}
