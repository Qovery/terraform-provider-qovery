//go:build unit && !integration

package qoveryapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

const isolationRefusedBody = `{"status":400,"detail":"Network isolation cannot be turned on: the cluster's engine does not apply it yet"}`

// environmentAPIRecorder answers every call with status and body, and keeps the method and path
// of each request it receives, and the JSON body of those that have one.
type environmentAPIRecorder struct {
	mu       sync.Mutex
	status   int
	body     string
	requests []string
	bodies   []map[string]any
}

func newEnvironmentAPIRecorder(t *testing.T, status int, body string) (*environmentAPIRecorder, environment.Repository) {
	t.Helper()
	rec := &environmentAPIRecorder{status: status, body: body}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		rec.requests = append(rec.requests, r.Method+" "+r.URL.Path)
		rec.mu.Unlock()

		raw, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		if len(raw) > 0 {
			var decoded map[string]any
			assert.NoError(t, json.Unmarshal(raw, &decoded))
			rec.mu.Lock()
			rec.bodies = append(rec.bodies, decoded)
			rec.mu.Unlock()
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rec.status)
		_, _ = w.Write([]byte(rec.body))
	}))
	t.Cleanup(server.Close)

	cfg := qovery.NewConfiguration()
	cfg.Servers = qovery.ServerConfigurations{{URL: server.URL}}
	repo, err := newEnvironmentQoveryAPI(qovery.NewAPIClient(cfg))
	require.NoError(t, err)
	return rec, repo
}

func (r *environmentAPIRecorder) onlyBody(t *testing.T) map[string]any {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.Len(t, r.bodies, 1)
	return r.bodies[0]
}

func environmentPayload(t *testing.T, mode string, isolated bool, openPorts []map[string]any) string {
	t.Helper()
	payload := map[string]any{
		"id":                   uuid.NewString(),
		"created_at":           "2026-12-21T10:00:00Z",
		"name":                 "staging",
		"organization":         map[string]any{"id": uuid.NewString()},
		"project":              map[string]any{"id": uuid.NewString()},
		"cloud_provider":       map[string]any{"provider": "AWS", "cluster": "eu-west-3"},
		"mode":                 mode,
		"cluster_id":           uuid.NewString(),
		"isolated":             isolated,
		"isolation_open_ports": openPorts,
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	return string(raw)
}

func TestEnvironmentQoveryAPI_CreateBodyCarriesIsolatedOnlyWhenSet(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName string
		Isolated *bool
	}{
		{TestName: "unset_is_absent_so_qovery_takes_the_cluster_default"},
		{TestName: "true", Isolated: new(true)},
		{TestName: "false", Isolated: new(false)},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			rec, repo := newEnvironmentAPIRecorder(t, http.StatusCreated, environmentPayload(t, "DEVELOPMENT", true, []map[string]any{}))
			mode := environment.ModeDevelopment
			env, err := repo.Create(context.Background(), uuid.NewString(), environment.CreateRepositoryRequest{
				Name:      "staging",
				ClusterID: new(uuid.NewString()),
				Mode:      &mode,
				Isolated:  tc.Isolated,
			})
			require.NoError(t, err)

			body := rec.onlyBody(t)
			value, sent := body["isolated"]
			if tc.Isolated == nil {
				assert.False(t, sent, "an unset isolated must be left out: %v", body)
			} else {
				assert.True(t, sent)
				assert.Equal(t, *tc.Isolated, value)
			}
			assert.NotContains(t, body, "isolation_open_ports")

			require.NotNil(t, env.Isolated)
			assert.True(t, *env.Isolated, "the environment holds the value Qovery returns")
		})
	}
}

func TestEnvironmentQoveryAPI_EditBodyCarriesNameModeAndNeverTheOpenPorts(t *testing.T) {
	t.Parallel()

	modes := []environment.Mode{environment.ModeDevelopment, environment.ModeStaging, environment.ModeProduction}
	isolatedValues := []struct {
		Name  string
		Value *bool
	}{
		{Name: "isolated_unset"},
		{Name: "isolated_true", Value: new(true)},
		{Name: "isolated_false", Value: new(false)},
	}

	for _, mode := range modes {
		for _, isolated := range isolatedValues {
			t.Run(mode.String()+"_"+isolated.Name, func(t *testing.T) {
				t.Parallel()

				rec, repo := newEnvironmentAPIRecorder(t, http.StatusOK, environmentPayload(t, mode.String(), false, []map[string]any{}))
				_, err := repo.Update(context.Background(), uuid.NewString(), environment.UpdateRepositoryRequest{
					Name:     new("staging"),
					Mode:     &mode,
					Isolated: isolated.Value,
				})
				require.NoError(t, err)

				body := rec.onlyBody(t)
				assert.Equal(t, "staging", body["name"])
				assert.Equal(t, mode.String(), body["mode"], "without mode, Qovery checks the edit against the default environment type")
				assert.NotContains(t, body, "isolation_open_ports", "a missing list keeps the open ports")
				value, sent := body["isolated"]
				if isolated.Value == nil {
					assert.False(t, sent, "an omitted isolated keeps the value: %v", body)
				} else {
					assert.Equal(t, *isolated.Value, value)
				}
			})
		}
	}
}

func TestEnvironmentQoveryAPI_EditOfAPreviewEnvironmentSendsNothing(t *testing.T) {
	t.Parallel()

	rec, repo := newEnvironmentAPIRecorder(t, http.StatusOK, environmentPayload(t, "PREVIEW", false, []map[string]any{}))
	mode := environment.ModePreview
	_, err := repo.Update(context.Background(), uuid.NewString(), environment.UpdateRepositoryRequest{Name: new("staging"), Mode: &mode})

	require.ErrorContains(t, err, environment.ErrInvalidModeParam.Error())
	rec.mu.Lock()
	defer rec.mu.Unlock()
	assert.Empty(t, rec.requests, "no request reaches Qovery")
}

func TestEnvironmentQoveryAPI_RefusedTurnOnKeepsQoveryMessage(t *testing.T) {
	t.Parallel()

	t.Run("create", func(t *testing.T) {
		t.Parallel()

		_, repo := newEnvironmentAPIRecorder(t, http.StatusBadRequest, isolationRefusedBody)
		env, err := repo.Create(context.Background(), uuid.NewString(), environment.CreateRepositoryRequest{Name: "staging", Isolated: new(true)})

		require.Error(t, err)
		assert.Nil(t, env)
		assert.Contains(t, err.Error(), "Network isolation cannot be turned on: the cluster's engine does not apply it yet")
	})

	t.Run("update", func(t *testing.T) {
		t.Parallel()

		_, repo := newEnvironmentAPIRecorder(t, http.StatusBadRequest, isolationRefusedBody)
		mode := environment.ModeProduction
		env, err := repo.Update(context.Background(), uuid.NewString(), environment.UpdateRepositoryRequest{Name: new("staging"), Mode: &mode, Isolated: new(true)})

		require.Error(t, err)
		assert.Nil(t, env)
		assert.Contains(t, err.Error(), "Network isolation cannot be turned on: the cluster's engine does not apply it yet")
	})
}

func TestEnvironmentQoveryAPI_GetReadsIsolationFromTheAPI(t *testing.T) {
	t.Parallel()

	serviceID := uuid.NewString()
	testCases := []struct {
		TestName      string
		Isolated      bool
		OpenPorts     []map[string]any
		ExpectedPorts []environment.IsolationOpenPort
	}{
		{TestName: "not_isolated_no_ports", Isolated: false, OpenPorts: []map[string]any{}, ExpectedPorts: []environment.IsolationOpenPort{}},
		{
			TestName: "isolated_with_ports",
			Isolated: true,
			OpenPorts: []map[string]any{
				{"service_id": serviceID, "port": 8080, "protocol": "TCP"},
				{"service_id": serviceID, "port": 5353, "protocol": "UDP"},
			},
			ExpectedPorts: []environment.IsolationOpenPort{
				{ServiceID: serviceID, Port: 8080, Protocol: "TCP"},
				{ServiceID: serviceID, Port: 5353, Protocol: "UDP"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			_, repo := newEnvironmentAPIRecorder(t, http.StatusOK, environmentPayload(t, "DEVELOPMENT", tc.Isolated, tc.OpenPorts))
			env, err := repo.Get(context.Background(), uuid.NewString())
			require.NoError(t, err)

			require.NotNil(t, env.Isolated)
			assert.Equal(t, tc.Isolated, *env.Isolated)
			assert.Equal(t, tc.ExpectedPorts, env.IsolationOpenPorts)
		})
	}
}

func TestEnvironmentQoveryAPI_EditBodyCarriesTheOpenPortsOnlyWhenSet(t *testing.T) {
	t.Parallel()

	serviceID := uuid.NewString()
	testCases := []struct {
		TestName string
		Ports    []environment.IsolationOpenPort
		Expected any
	}{
		{TestName: "nil_is_absent_so_qovery_keeps_the_list"},
		{TestName: "empty_is_sent_as_an_empty_list_which_clears_it", Ports: []environment.IsolationOpenPort{}, Expected: []any{}},
		{
			TestName: "tcp_and_udp",
			Ports: []environment.IsolationOpenPort{
				{ServiceID: serviceID, Port: 8080, Protocol: "TCP"},
				{ServiceID: serviceID, Port: 5353, Protocol: "UDP"},
			},
			Expected: []any{
				map[string]any{"service_id": serviceID, "port": float64(8080), "protocol": "TCP"},
				map[string]any{"service_id": serviceID, "port": float64(5353), "protocol": "UDP"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			rec, repo := newEnvironmentAPIRecorder(t, http.StatusOK, environmentPayload(t, "PRODUCTION", true, []map[string]any{}))
			mode := environment.ModeProduction
			_, err := repo.Update(context.Background(), uuid.NewString(), environment.UpdateRepositoryRequest{
				Name:               new("staging"),
				Mode:               &mode,
				IsolationOpenPorts: tc.Ports,
			})
			require.NoError(t, err)

			body := rec.onlyBody(t)
			value, sent := body["isolation_open_ports"]
			if tc.Expected == nil {
				assert.False(t, sent, "a nil list must be left out: %v", body)
			} else {
				assert.Equal(t, tc.Expected, value)
			}
			assert.NotContains(t, body, "isolated")
		})
	}
}

func TestEnvironmentQoveryAPI_EditOfAnUnknownProtocolSendsNothing(t *testing.T) {
	t.Parallel()

	rec, repo := newEnvironmentAPIRecorder(t, http.StatusOK, environmentPayload(t, "PRODUCTION", true, []map[string]any{}))
	mode := environment.ModeProduction
	_, err := repo.Update(context.Background(), uuid.NewString(), environment.UpdateRepositoryRequest{
		Name:               new("staging"),
		Mode:               &mode,
		IsolationOpenPorts: []environment.IsolationOpenPort{{ServiceID: uuid.NewString(), Port: 8080, Protocol: "SCTP"}},
	})

	require.ErrorContains(t, err, "SCTP")
	assert.Empty(t, rec.bodies)
}
