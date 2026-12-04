package member

import (
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/pkg/errors"
)

var (
	ErrInvalidMember              = errors.New("invalid organization member")
	ErrInvalidOrganizationIdParam = errors.New("invalid organization id param")
	ErrInvalidEmailParam          = errors.New("invalid email param")
	ErrInvalidInviteRequest       = errors.New("invalid organization member invite request")
	ErrInvalidUpdateRoleRequest   = errors.New("invalid organization member update role request")
	// ErrMultipleRolesOnInvitation is returned when several roles are requested for a pending
	// invitation: the invitation API carries a single role, so the member can only hold several
	// once the invitation is accepted.
	ErrMultipleRolesOnInvitation = errors.New("a pending invitation can carry only one role: set several roles once the invitation is accepted")
)

// MaxMemberRoles is the number of roles the API accepts on a member.
const MaxMemberRoles = 10

// Invitation statuses exposed in the terraform state. PENDING and EXPIRED come from the
// invitation API; ACCEPTED is synthesized when the email is found in the active member list.
const (
	StatusPending  = "PENDING"
	StatusExpired  = "EXPIRED"
	StatusAccepted = "ACCEPTED"
)

// Member represents an organization member in either lifecycle state. While the invitation
// is pending, ID is the invite UUID and UserID is nil; once accepted, ID and UserID both
// hold the user id (the identity provider subject, e.g. `github|12345` — not a UUID).
// RoleIDs lists every role of the member, the first one first; RoleID is that first role.
// A pending invitation carries a single role.
type Member struct {
	ID               string    `validate:"required"`
	OrganizationID   uuid.UUID `validate:"required"`
	Email            string    `validate:"required,email"`
	RoleID           *string
	RoleIDs          []string
	UserID           *string
	InvitationStatus string `validate:"required"`
}

func (m Member) Validate() error {
	if err := validator.New().Struct(m); err != nil {
		return errors.Wrap(err, ErrInvalidMember.Error())
	}
	return nil
}

type InviteRequest struct {
	Email  string `validate:"required,email"`
	RoleID string `validate:"required,uuid"`
}

func (r InviteRequest) Validate() error {
	if err := validator.New().Struct(r); err != nil {
		return errors.Wrap(err, ErrInvalidInviteRequest.Error())
	}
	return nil
}

// UpdateRoleRequest replaces every role of the member with RoleIDs.
type UpdateRoleRequest struct {
	RoleIDs []string `validate:"required,min=1,max=10,unique,dive,uuid"`
}

func (r UpdateRoleRequest) Validate() error {
	if err := validator.New().Struct(r); err != nil {
		return errors.Wrap(err, ErrInvalidUpdateRoleRequest.Error())
	}
	return nil
}

// ValidateEmail checks a standalone email parameter (Get/Update/Delete key).
func ValidateEmail(email string) error {
	if err := validator.New().Var(email, "required,email"); err != nil {
		return errors.Wrap(err, ErrInvalidEmailParam.Error())
	}
	return nil
}
