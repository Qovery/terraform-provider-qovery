package environment

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pkg/errors"
)

// MaxAllowedTrafficSources is the most entries Qovery keeps in an environment's list.
const MaxAllowedTrafficSources = 50

// ForbiddenReasonIPNotAllowed is the `error` of a 403 refusing a token used from outside its allowed IP ranges.
const ForbiddenReasonIPNotAllowed = "IP_NOT_ALLOWED"

var (
	ErrFailedToGetAllowedTrafficSources    = errors.New("failed to get the allowed traffic sources of the environment")
	ErrFailedToCreateAllowedTrafficSources = errors.New("failed to create the allowed traffic sources of the environment")
	ErrFailedToSetAllowedTrafficSources    = errors.New("failed to set the allowed traffic sources of the environment")
	ErrFailedToClearAllowedTrafficSources  = errors.New("failed to clear the allowed traffic sources of the environment")
)

// AllowedTrafficSource is one entry of an environment's allowed traffic sources. Kind stays a
// string: Qovery can return a kind added after this provider version.
type AllowedTrafficSource struct {
	Kind string
	ID   string
}

func (s AllowedTrafficSource) String() string {
	return s.Kind + " " + s.ID
}

// AllowedTrafficSources is an environment's list as Qovery holds it.
type AllowedTrafficSources struct {
	// Sources holds every entry, those the caller can't view included.
	Sources []AllowedTrafficSource
	// RemovedSinceLastDeploy holds the entries removed from the list that may still connect until
	// the environment's next successful deploy or restart.
	RemovedSinceLastDeploy []AllowedTrafficSource
	// Isolated tells whether the environment asks for network isolation.
	Isolated bool
}

// AllowedTrafficSourcesRepository reads and replaces an environment's allowed traffic sources.
// Set replaces the whole list, and an empty list clears it. Both return an
// AllowedTrafficSourcesRefusedError for a 400, an AllowedTrafficSourcesForbiddenError for a 403,
// and an AllowedTrafficSourcesUnknownOutcomeError when Qovery may or may not have saved the list.
type AllowedTrafficSourcesRepository interface {
	Get(ctx context.Context, environmentID string) (*AllowedTrafficSources, error)
	Set(ctx context.Context, environmentID string, sources []AllowedTrafficSource) (*AllowedTrafficSources, error)
}

// AllowedTrafficSourcesWrite is the outcome of a write.
type AllowedTrafficSourcesWrite struct {
	// Recorded is the list the Terraform state takes. Nil leaves the state as it was.
	Recorded *AllowedTrafficSources
	// Warnings are shown after the write, whether it failed or not.
	Warnings []string
}

// AllowedTrafficSourcesService handles an environment's allowed traffic sources as one list.
// Every error it returns that is a 404 (apierrors.IsErrHTTPNotFound) means the environment
// itself answered 404: a 404 of the list's route alone is never one.
type AllowedTrafficSourcesService interface {
	Get(ctx context.Context, environmentID string) (*AllowedTrafficSources, error)
	// Create writes the list, and refuses to replace a different list the environment already holds.
	Create(ctx context.Context, environmentID string, sources []AllowedTrafficSource) (AllowedTrafficSourcesWrite, error)
	// Set replaces the list.
	Set(ctx context.Context, environmentID string, sources []AllowedTrafficSource) (AllowedTrafficSourcesWrite, error)
	// Clear empties the list. An environment that no longer exists counts as cleared.
	Clear(ctx context.Context, environmentID string) (AllowedTrafficSourcesWrite, error)
}

// AllowedTrafficSourceRefusal is one refusal of a 400. Kind and ID are empty when it refuses the
// whole request.
type AllowedTrafficSourceRefusal struct {
	Code    string
	Kind    string
	ID      string
	Message string
}

// WholeRequest tells whether the refusal names no entry.
func (r AllowedTrafficSourceRefusal) WholeRequest() bool {
	return r.Kind == "" && r.ID == ""
}

func (r AllowedTrafficSourceRefusal) String() string {
	if r.WholeRequest() {
		return fmt.Sprintf("%s: %s. Nothing was saved, the removals included.", r.Code, strings.TrimRight(r.Message, ". "))
	}
	return fmt.Sprintf("%s %s: %s: %s", r.Kind, r.ID, r.Code, r.Message)
}

// AllowedTrafficSourcesRefusedError is a 400: Qovery saved nothing.
type AllowedTrafficSourcesRefusedError struct {
	Refusals []AllowedTrafficSourceRefusal
	// Detail is the server's message, used when it lists no refusal.
	Detail string
}

func (e AllowedTrafficSourcesRefusedError) Error() string {
	if len(e.Refusals) == 0 {
		return fmt.Sprintf("Qovery refused the list: %s. Nothing was saved.", strings.TrimRight(e.Detail, ". "))
	}
	lines := make([]string, 0, len(e.Refusals))
	for _, r := range e.Refusals {
		lines = append(lines, r.String())
	}
	return strings.Join(lines, "\n")
}

// AllowedTrafficSourcesForbiddenError is a 403. Reason is the body's `error`, empty for a role
// refusal. Write tells that the 403 answered a write, which then changed nothing.
type AllowedTrafficSourcesForbiddenError struct {
	EnvironmentID string
	Reason        string
	Message       string
	RequestID     string
	Write         bool
}

func (e AllowedTrafficSourcesForbiddenError) Error() string {
	var b strings.Builder
	if e.Reason == ForbiddenReasonIPNotAllowed {
		b.WriteString("This API token can't be used from the caller's IP address: Qovery refused the request (403 IP_NOT_ALLOWED).")
	} else {
		fmt.Fprintf(&b, "Qovery refused this token access to the allowed traffic sources of environment %s (403): its role doesn't allow it, or it lost access to the environment. Reading the list takes the Viewer permission on the environment and on its cluster, and changing it also takes the Manager permission on the environment.", e.EnvironmentID)
	}
	if e.Message != "" {
		fmt.Fprintf(&b, " Qovery's message: %s", e.Message)
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " (request id %s)", e.RequestID)
	}
	if e.Write {
		b.WriteString(" Nothing was changed.")
	}
	return b.String()
}

// AllowedTrafficSourcesUnknownOutcomeError is a write whose outcome is unknown: a 5xx, a timeout,
// a lost connection, or a success Qovery answered with a body that can't be read.
type AllowedTrafficSourcesUnknownOutcomeError struct {
	Err error
}

func (e AllowedTrafficSourcesUnknownOutcomeError) Error() string {
	return e.Err.Error()
}

func (e AllowedTrafficSourcesUnknownOutcomeError) Unwrap() error {
	return e.Err
}

// AllowedTrafficSourcesMismatchError tells that the list Qovery holds differs from the one written.
type AllowedTrafficSourcesMismatchError struct {
	Missing []AllowedTrafficSource
	Extra   []AllowedTrafficSource
}

func (e AllowedTrafficSourcesMismatchError) Error() string {
	var parts []string
	if len(e.Missing) > 0 {
		parts = append(parts, fmt.Sprintf("it lacks [%s]", joinAllowedTrafficSources(e.Missing)))
	}
	if len(e.Extra) > 0 {
		parts = append(parts, fmt.Sprintf("it holds [%s] that the configuration doesn't", joinAllowedTrafficSources(e.Extra)))
	}
	return fmt.Sprintf("The list Qovery holds differs from the configuration: %s. The state records Qovery's list.", strings.Join(parts, ", and "))
}

// AllowedTrafficSourcesExistError refuses a create over a different list set outside this resource.
type AllowedTrafficSourcesExistError struct {
	EnvironmentID string
	Existing      int
	Planned       int
}

func (e AllowedTrafficSourcesExistError) Error() string {
	return fmt.Sprintf(
		"Environment %s already holds %d allowed traffic sources, which differ from the %d in the configuration, and nothing was written. Import the list with `terraform import` and the environment id, then plan again: creating over it would drop entries set outside this resource.",
		e.EnvironmentID, e.Existing, e.Planned,
	)
}

// DiffAllowedTrafficSources returns the entries of want that got lacks, and those of got that want lacks.
func DiffAllowedTrafficSources(want, got []AllowedTrafficSource) (missing, extra []AllowedTrafficSource) {
	return subtractAllowedTrafficSources(want, got), subtractAllowedTrafficSources(got, want)
}

// SameAllowedTrafficSources tells whether a and b hold the same entries, in any order.
func SameAllowedTrafficSources(a, b []AllowedTrafficSource) bool {
	missing, extra := DiffAllowedTrafficSources(a, b)
	return len(missing) == 0 && len(extra) == 0
}

func subtractAllowedTrafficSources(from, minus []AllowedTrafficSource) []AllowedTrafficSource {
	held := make(map[AllowedTrafficSource]struct{}, len(minus))
	for _, s := range minus {
		held[s] = struct{}{}
	}
	var left []AllowedTrafficSource
	for _, s := range from {
		if _, ok := held[s]; !ok {
			left = append(left, s)
		}
	}
	return left
}

func joinAllowedTrafficSources(sources []AllowedTrafficSource) string {
	names := make([]string, 0, len(sources))
	for _, s := range sources {
		names = append(names, s.String())
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// AllowedTrafficSourcesWarnings returns the warnings due after a write that left list in Qovery.
// withIsolation adds the one for an environment that isn't isolated.
func AllowedTrafficSourcesWarnings(environmentID string, list *AllowedTrafficSources, withIsolation bool) []string {
	if list == nil {
		return nil
	}
	var warnings []string
	if len(list.RemovedSinceLastDeploy) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"These sources were removed from the list of environment %s and may still connect until its next successful deploy or restart: [%s].",
			environmentID, joinAllowedTrafficSources(list.RemovedSinceLastDeploy),
		))
	}
	if withIsolation && !list.Isolated && len(list.Sources) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"Environment %s isn't isolated: its allowed traffic sources have no effect until it is.",
			environmentID,
		))
	}
	return warnings
}
