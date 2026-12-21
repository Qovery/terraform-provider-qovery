//go:build unit

package services_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/application/services"
	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

const openPortsRefusedBody = `{"status":400,"detail":"isolation_open_ports: service is not a service of this environment"}`

// openPortsAPI serves one environment: GET answers with its mode and stored ports, PUT keeps the
// JSON body and answers with putStatus and the ports of the body less those in drop.
type openPortsAPI struct {
	mu        sync.Mutex
	id        string
	mode      string
	stored    []map[string]any
	getStatus int
	putStatus int
	drop      map[string]bool
	puts      []map[string]any
}

func newOpenPortsAPI(t *testing.T, mode string) (*openPortsAPI, environment.IsolationOpenPortsService) {
	t.Helper()
	api := &openPortsAPI{id: uuid.NewString(), mode: mode, stored: []map[string]any{}, getStatus: http.StatusOK, putStatus: http.StatusOK}
	projectID, clusterID := uuid.NewString(), uuid.NewString()

	payload := func(ports []map[string]any) []byte {
		raw, err := json.Marshal(map[string]any{
			"id":                   api.id,
			"created_at":           "2026-12-21T10:00:00Z",
			"name":                 "staging",
			"organization":         map[string]any{"id": uuid.NewString()},
			"project":              map[string]any{"id": projectID},
			"cloud_provider":       map[string]any{"provider": "AWS", "cluster": "eu-west-3"},
			"mode":                 api.mode,
			"cluster_id":           clusterID,
			"isolated":             true,
			"isolation_open_ports": ports,
		})
		require.NoError(t, err)
		return raw
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/environment/"+api.id {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}

		switch r.Method {
		case http.MethodGet:
			w.WriteHeader(api.getStatus)
			if api.getStatus == http.StatusOK {
				_, _ = w.Write(payload(api.stored))
			}
		case http.MethodPut:
			raw, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			var body map[string]any
			assert.NoError(t, json.Unmarshal(raw, &body))
			api.puts = append(api.puts, body)

			w.WriteHeader(api.putStatus)
			if api.putStatus != http.StatusOK {
				_, _ = w.Write([]byte(openPortsRefusedBody))
				return
			}
			kept := []map[string]any{}
			if ports, ok := body["isolation_open_ports"].([]any); ok {
				for _, p := range ports {
					port := p.(map[string]any)
					if !api.drop[port["service_id"].(string)] {
						kept = append(kept, port)
					}
				}
			}
			api.stored = kept
			_, _ = w.Write(payload(kept))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	svc, err := services.New(services.WithQoveryRepository("test-token", "test", server.URL, server.Client()))
	require.NoError(t, err)
	return api, svc.EnvironmentIsolationOpenPorts
}

func (a *openPortsAPI) onlyPut(t *testing.T) map[string]any {
	t.Helper()
	a.mu.Lock()
	defer a.mu.Unlock()
	require.Len(t, a.puts, 1)
	return a.puts[0]
}

func TestEnvironmentIsolationOpenPortsService_SetSendsNameModeAndPortsNeverIsolated(t *testing.T) {
	t.Parallel()

	serviceID := uuid.NewString()
	ports := []environment.IsolationOpenPort{
		{ServiceID: serviceID, Port: 8080, Protocol: "TCP"},
		{ServiceID: serviceID, Port: 5353, Protocol: "UDP"},
	}

	for _, mode := range []environment.Mode{environment.ModeDevelopment, environment.ModeStaging, environment.ModeProduction} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()

			api, svc := newOpenPortsAPI(t, mode.String())
			env, err := svc.Set(context.Background(), api.id, ports)
			require.NoError(t, err)

			body := api.onlyPut(t)
			assert.Equal(t, "staging", body["name"])
			assert.Equal(t, mode.String(), body["mode"], "without mode, Qovery checks the edit against the default environment type")
			assert.NotContains(t, body, "isolated", "the open ports never change isolated")
			assert.Equal(t, []any{
				map[string]any{"service_id": serviceID, "port": float64(8080), "protocol": "TCP"},
				map[string]any{"service_id": serviceID, "port": float64(5353), "protocol": "UDP"},
			}, body["isolation_open_ports"])

			assert.Equal(t, ports, env.IsolationOpenPorts, "the environment holds the list Qovery answers with")
		})
	}
}

// A nil list would be left out of the body, which Qovery reads as keep.
func TestEnvironmentIsolationOpenPortsService_SetOfNoPortsSendsAnEmptyList(t *testing.T) {
	t.Parallel()

	for name, ports := range map[string][]environment.IsolationOpenPort{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
			api.stored = []map[string]any{{"service_id": uuid.NewString(), "port": 8080, "protocol": "TCP"}}
			env, err := svc.Set(context.Background(), api.id, ports)
			require.NoError(t, err)

			body := api.onlyPut(t)
			assert.Equal(t, []any{}, body["isolation_open_ports"])
			assert.Empty(t, env.IsolationOpenPorts)
		})
	}
}

func TestEnvironmentIsolationOpenPortsService_ClearSendsAnEmptyListNeverIsolated(t *testing.T) {
	t.Parallel()

	for _, mode := range []environment.Mode{environment.ModeDevelopment, environment.ModeStaging, environment.ModeProduction} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()

			api, svc := newOpenPortsAPI(t, mode.String())
			api.stored = []map[string]any{{"service_id": uuid.NewString(), "port": 8080, "protocol": "TCP"}}
			require.NoError(t, svc.Clear(context.Background(), api.id))

			body := api.onlyPut(t)
			assert.Equal(t, "staging", body["name"])
			assert.Equal(t, mode.String(), body["mode"])
			assert.NotContains(t, body, "isolated")
			assert.Equal(t, []any{}, body["isolation_open_ports"], "a missing list would keep the ports open")
		})
	}
}

func TestEnvironmentIsolationOpenPortsService_ClearOfAGoneEnvironment(t *testing.T) {
	t.Parallel()

	t.Run("get_404", func(t *testing.T) {
		t.Parallel()

		api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
		api.getStatus = http.StatusNotFound
		require.NoError(t, svc.Clear(context.Background(), api.id))
		assert.Empty(t, api.puts)
	})

	t.Run("put_404", func(t *testing.T) {
		t.Parallel()

		api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
		api.putStatus = http.StatusNotFound
		require.NoError(t, svc.Clear(context.Background(), api.id))
	})
}

// A delete whose GET or PUT fails with anything but a real 404 fails too, so no port stays open
// behind a removed resource. A 403 can be a token that lost access, not a gone environment.
func TestEnvironmentIsolationOpenPortsService_ClearRefusedFails(t *testing.T) {
	t.Parallel()

	t.Run("put_400", func(t *testing.T) {
		t.Parallel()

		api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
		api.putStatus = http.StatusBadRequest
		err := svc.Clear(context.Background(), api.id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), environment.ErrFailedToClearIsolationOpenPorts.Error())
	})

	t.Run("put_403", func(t *testing.T) {
		t.Parallel()

		api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
		api.putStatus = http.StatusForbidden
		err := svc.Clear(context.Background(), api.id)
		require.Error(t, err, "the environment was just read: a 403 is a refused edit, not a gone environment")
		assert.Contains(t, err.Error(), environment.ErrFailedToClearIsolationOpenPorts.Error())
	})

	t.Run("get_403", func(t *testing.T) {
		t.Parallel()

		api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
		api.getStatus = http.StatusForbidden
		err := svc.Clear(context.Background(), api.id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), environment.ErrFailedToClearIsolationOpenPorts.Error())
		assert.Empty(t, api.puts)
	})

	t.Run("get_500", func(t *testing.T) {
		t.Parallel()

		api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
		api.getStatus = http.StatusInternalServerError
		err := svc.Clear(context.Background(), api.id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), environment.ErrFailedToClearIsolationOpenPorts.Error())
		assert.Empty(t, api.puts)
	})
}

func TestEnvironmentIsolationOpenPortsService_GetOfAForbiddenEnvironmentIsNotA404(t *testing.T) {
	t.Parallel()

	api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
	api.getStatus = http.StatusForbidden
	_, err := svc.Get(context.Background(), api.id)
	require.Error(t, err)
	assert.False(t, apierrors.IsErrHTTPNotFound(err), "the resource stays in state on a 403: %v", err)
}

func TestEnvironmentIsolationOpenPortsService_GetOfAGoneEnvironmentIsNotFound(t *testing.T) {
	t.Parallel()

	api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
	api.getStatus = http.StatusNotFound
	_, err := svc.Get(context.Background(), api.id)
	require.Error(t, err)
	assert.True(t, apierrors.IsErrHTTPNotFound(err), "the resource leaves the state on a 404: %v", err)
}

func TestEnvironmentIsolationOpenPortsService_RefusedSetKeepsQoveryMessage(t *testing.T) {
	t.Parallel()

	api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
	api.putStatus = http.StatusBadRequest
	env, err := svc.Set(context.Background(), api.id, []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}})

	require.Error(t, err)
	assert.Nil(t, env)
	assert.Contains(t, err.Error(), "isolation_open_ports: service is not a service of this environment")
}

// Qovery refuses every edit of a preview environment: the service sends nothing and says what to do.
func TestEnvironmentIsolationOpenPortsService_PreviewEnvironmentSendsNothing(t *testing.T) {
	t.Parallel()

	api, svc := newOpenPortsAPI(t, environment.ModePreview.String())

	_, err := svc.Set(context.Background(), api.id, []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "TCP"}})
	require.ErrorIs(t, err, environment.ErrPreviewEnvironmentOpenPorts)

	err = svc.Clear(context.Background(), api.id)
	require.ErrorIs(t, err, environment.ErrPreviewEnvironmentOpenPorts)
	assert.Contains(t, err.Error(), "terraform state rm")
	assert.NotContains(t, err.Error(), "configuration", "a destroy fails too: only terraform state rm works")

	assert.Empty(t, api.puts)
}

// Qovery accepts the stored id of a service deleted since, then leaves it out of its answer.
func TestEnvironmentIsolationOpenPortsService_DroppedPortNamesTheService(t *testing.T) {
	t.Parallel()

	kept, deleted := uuid.NewString(), uuid.NewString()
	api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
	api.drop = map[string]bool{deleted: true}

	env, err := svc.Set(context.Background(), api.id, []environment.IsolationOpenPort{
		{ServiceID: kept, Port: 8080, Protocol: "TCP"},
		{ServiceID: deleted, Port: 9090, Protocol: "TCP"},
	})

	require.Error(t, err)
	var dropped environment.DroppedIsolationOpenPortsError
	require.ErrorAs(t, err, &dropped)
	assert.Equal(t, []environment.IsolationOpenPort{{ServiceID: deleted, Port: 9090, Protocol: "TCP"}}, dropped.Ports)
	assert.Contains(t, err.Error(), deleted)
	assert.NotContains(t, err.Error(), kept)
	assert.Contains(t, err.Error(), "Remove these entries from `ports`")

	require.NotNil(t, env, "the caller records the list Qovery kept")
	assert.Equal(t, []environment.IsolationOpenPort{{ServiceID: kept, Port: 8080, Protocol: "TCP"}}, env.IsolationOpenPorts)
}

func TestEnvironmentIsolationOpenPortsService_InvalidEnvironmentIDSendsNothing(t *testing.T) {
	t.Parallel()

	api, svc := newOpenPortsAPI(t, environment.ModeProduction.String())
	ctx := context.Background()

	for _, id := range []string{"", "not-a-uuid"} {
		_, err := svc.Get(ctx, id)
		assert.ErrorContains(t, err, environment.ErrInvalidEnvironmentIDParam.Error())
		_, err = svc.Set(ctx, id, nil)
		assert.ErrorContains(t, err, environment.ErrInvalidEnvironmentIDParam.Error())
		assert.ErrorContains(t, svc.Clear(ctx, id), environment.ErrInvalidEnvironmentIDParam.Error())
	}
	assert.Empty(t, api.puts)
}
