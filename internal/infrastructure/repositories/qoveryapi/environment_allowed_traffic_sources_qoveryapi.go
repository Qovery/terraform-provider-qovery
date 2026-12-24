package qoveryapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/pkg/errors"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

// environmentAllowedTrafficSourcesQoveryAPI implements the interface environment.AllowedTrafficSourcesRepository.
type environmentAllowedTrafficSourcesQoveryAPI struct {
	client *qovery.APIClient
}

// newEnvironmentAllowedTrafficSourcesQoveryAPI return a new instance of an environment.AllowedTrafficSourcesRepository that uses Qovery's API.
func newEnvironmentAllowedTrafficSourcesQoveryAPI(client *qovery.APIClient) (environment.AllowedTrafficSourcesRepository, error) {
	if client == nil {
		return nil, ErrInvalidQoveryAPIClient
	}

	return &environmentAllowedTrafficSourcesQoveryAPI{
		client: client,
	}, nil
}

// Get calls Qovery's API to read the allowed traffic sources of the environment.
func (c environmentAllowedTrafficSourcesQoveryAPI) Get(ctx context.Context, environmentID string) (*environment.AllowedTrafficSources, error) {
	list, resp, err := c.client.EnvironmentNetworkAPI.
		GetEnvironmentAllowedTrafficSources(ctx, environmentID).
		Execute()
	return newDomainAllowedTrafficSourcesResult(apierrors.APIActionRead, environmentID, list, resp, err)
}

// Set calls Qovery's API to replace the allowed traffic sources of the environment with sources.
func (c environmentAllowedTrafficSourcesQoveryAPI) Set(ctx context.Context, environmentID string, sources []environment.AllowedTrafficSource) (*environment.AllowedTrafficSources, error) {
	list, resp, err := c.client.EnvironmentNetworkAPI.
		EditEnvironmentAllowedTrafficSources(ctx, environmentID).
		EnvironmentAllowedTrafficSourcesRequest(newQoveryAllowedTrafficSourcesRequest(sources)).
		Execute()
	return newDomainAllowedTrafficSourcesResult(apierrors.APIActionUpdate, environmentID, list, resp, err)
}

// newQoveryAllowedTrafficSourcesRequest returns the body of the PUT, never with a null list: an
// empty one clears it.
func newQoveryAllowedTrafficSourcesRequest(sources []environment.AllowedTrafficSource) qovery.EnvironmentAllowedTrafficSourcesRequest {
	req := qovery.EnvironmentAllowedTrafficSourcesRequest{Sources: make([]qovery.AllowedTrafficSourceRequest, 0, len(sources))}
	for _, s := range sources {
		req.Sources = append(req.Sources, qovery.AllowedTrafficSourceRequest{Kind: qovery.AllowedTrafficSourceKind(s.Kind), Id: s.ID})
	}
	return req
}

func newDomainAllowedTrafficSourcesResult(action apierrors.APIAction, environmentID string, list *qovery.EnvironmentAllowedTrafficSourcesResponse, resp *http.Response, err error) (*environment.AllowedTrafficSources, error) {
	if resp == nil {
		// No response: the request may have reached Qovery before the connection was lost.
		return nil, environment.AllowedTrafficSourcesUnknownOutcomeError{
			Err: apierrors.NewAPIError(action, apierrors.APIResourceEnvironmentAllowedTrafficSources, environmentID, nil, err),
		}
	}

	body := bufferResponseBody(resp)
	switch {
	case resp.StatusCode < 300:
		if err == nil && list != nil {
			return newDomainAllowedTrafficSourcesFromQovery(list), nil
		}
		if decoded := decodeAllowedTrafficSourcesBody(body); decoded != nil {
			return decoded, nil
		}
		if err == nil {
			err = errors.New("the response holds no list")
		}
		return nil, environment.AllowedTrafficSourcesUnknownOutcomeError{
			Err: apierrors.NewAPIError(action, apierrors.APIResourceEnvironmentAllowedTrafficSources, environmentID, resp, err),
		}
	case resp.StatusCode == http.StatusBadRequest:
		return nil, decodeAllowedTrafficSourcesRefusal(body, resp.Status)
	case resp.StatusCode == http.StatusForbidden:
		return nil, decodeAllowedTrafficSourcesForbidden(environmentID, body, action == apierrors.APIActionUpdate)
	case resp.StatusCode >= 500:
		return nil, environment.AllowedTrafficSourcesUnknownOutcomeError{
			Err: apierrors.NewAPIError(action, apierrors.APIResourceEnvironmentAllowedTrafficSources, environmentID, resp, err),
		}
	default:
		return nil, apierrors.NewAPIError(action, apierrors.APIResourceEnvironmentAllowedTrafficSources, environmentID, resp, err)
	}
}

// bufferResponseBody reads the body and puts it back, so an APIError can still read it.
func bufferResponseBody(resp *http.Response) []byte {
	if resp.Body == nil {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	return body
}

func newDomainAllowedTrafficSourcesFromQovery(list *qovery.EnvironmentAllowedTrafficSourcesResponse) *environment.AllowedTrafficSources {
	sources := make([]environment.AllowedTrafficSource, 0, len(list.Sources))
	for _, s := range list.Sources {
		sources = append(sources, environment.AllowedTrafficSource{Kind: string(s.Kind), ID: s.Id})
	}
	removed := make([]environment.AllowedTrafficSource, 0, len(list.RemovedSinceLastDeploy))
	for _, s := range list.RemovedSinceLastDeploy {
		removed = append(removed, environment.AllowedTrafficSource{Kind: string(s.Kind), ID: s.Id})
	}
	return &environment.AllowedTrafficSources{
		Sources:                sources,
		RemovedSinceLastDeploy: removed,
		Isolated:               list.Isolation.Isolated,
	}
}

type allowedTrafficSourceBody struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// allowedTrafficSourcesBody holds only what the state needs, so a kind, state or reason added to
// Qovery after this client still reads.
type allowedTrafficSourcesBody struct {
	Sources                *[]allowedTrafficSourceBody `json:"sources"`
	RemovedSinceLastDeploy []allowedTrafficSourceBody  `json:"removed_since_last_deploy"`
	Isolation              struct {
		Isolated bool `json:"isolated"`
	} `json:"isolation"`
}

// decodeAllowedTrafficSourcesBody returns nil for a body that holds no list.
func decodeAllowedTrafficSourcesBody(body []byte) *environment.AllowedTrafficSources {
	var decoded allowedTrafficSourcesBody
	if err := json.Unmarshal(body, &decoded); err != nil || decoded.Sources == nil {
		return nil
	}

	sources := make([]environment.AllowedTrafficSource, 0, len(*decoded.Sources))
	for _, s := range *decoded.Sources {
		sources = append(sources, environment.AllowedTrafficSource(s))
	}
	removed := make([]environment.AllowedTrafficSource, 0, len(decoded.RemovedSinceLastDeploy))
	for _, s := range decoded.RemovedSinceLastDeploy {
		removed = append(removed, environment.AllowedTrafficSource(s))
	}
	return &environment.AllowedTrafficSources{
		Sources:                sources,
		RemovedSinceLastDeploy: removed,
		Isolated:               decoded.Isolation.Isolated,
	}
}

// allowedTrafficSourcesProblemBody reads code and kind as strings: the client refuses a code
// added to Qovery after it.
type allowedTrafficSourcesProblemBody struct {
	Detail string `json:"detail"`
	Errors []struct {
		Code    string  `json:"code"`
		Kind    *string `json:"kind"`
		ID      *string `json:"id"`
		Message string  `json:"message"`
	} `json:"errors"`
}

func decodeAllowedTrafficSourcesRefusal(body []byte, status string) environment.AllowedTrafficSourcesRefusedError {
	var decoded allowedTrafficSourcesProblemBody
	if err := json.Unmarshal(body, &decoded); err != nil {
		return environment.AllowedTrafficSourcesRefusedError{Detail: status}
	}

	refused := environment.AllowedTrafficSourcesRefusedError{Detail: decoded.Detail}
	if refused.Detail == "" {
		refused.Detail = status
	}
	for _, e := range decoded.Errors {
		refusal := environment.AllowedTrafficSourceRefusal{Code: e.Code, Message: e.Message}
		if e.Kind != nil {
			refusal.Kind = *e.Kind
		}
		if e.ID != nil {
			refusal.ID = *e.ID
		}
		refused.Refusals = append(refused.Refusals, refusal)
	}
	return refused
}

// forbiddenBody leaves out client_ip, which would end up in CI logs.
type forbiddenBody struct {
	Error     string `json:"error"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

func decodeAllowedTrafficSourcesForbidden(environmentID string, body []byte, write bool) environment.AllowedTrafficSourcesForbiddenError {
	var decoded forbiddenBody
	_ = json.Unmarshal(body, &decoded)
	return environment.AllowedTrafficSourcesForbiddenError{
		EnvironmentID: environmentID,
		Reason:        decoded.Error,
		Message:       decoded.Message,
		RequestID:     decoded.RequestID,
		Write:         write,
	}
}
