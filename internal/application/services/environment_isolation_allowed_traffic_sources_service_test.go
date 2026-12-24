//go:build unit

package services_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/application/services"
	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

const (
	ipNotAllowedBody   = `{"error":"IP_NOT_ALLOWED","message":"This token can't be used from this address.","client_ip":"203.0.113.7","request_id":"req-42"}`
	roleRefusedBody    = `{"message":"Access denied"}`
	notAvailableYetMsg = "Adding allowed traffic sources isn't available yet"
)

// trafficSourcesAPI serves one environment's allowed traffic sources and the environment itself.
// GET returns the stored list, or readBackStatus and readBackBody once a PUT was received. PUT
// keeps its body, stores it less the ids in drop when save is true, and answers putStatus (with
// putBody when it isn't 200); hangUp closes the connection instead of answering.
type trafficSourcesAPI struct {
	mu sync.Mutex

	id       string
	stored   []map[string]any
	removed  []map[string]any
	isolated bool

	environmentStatus int
	getStatus         int
	getBody           string
	failGetsAfterPut  bool
	readBackStatus    int
	readBackBody      string
	putStatus         int
	putBody           string
	save              bool
	hangUp            bool
	drop              map[string]bool

	puts     []map[string]any
	requests []string
}

func newTrafficSourcesAPI(t *testing.T) (*trafficSourcesAPI, environment.AllowedTrafficSourcesService) {
	t.Helper()
	api := &trafficSourcesAPI{
		id:                uuid.NewString(),
		stored:            []map[string]any{},
		removed:           []map[string]any{},
		isolated:          true,
		environmentStatus: http.StatusOK,
		getStatus:         http.StatusOK,
		putStatus:         http.StatusOK,
		save:              true,
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		api.requests = append(api.requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/environment/"+api.id:
			w.WriteHeader(api.environmentStatus)
			if api.environmentStatus == http.StatusOK {
				_, _ = w.Write([]byte(environmentPayloadFor(t, api.id)))
			}
		case r.Method == http.MethodGet && r.URL.Path == "/environment/"+api.id+"/allowedTrafficSources":
			status, body := api.getStatus, api.getBody
			if api.failGetsAfterPut && len(api.puts) > 0 {
				status, body = http.StatusInternalServerError, `{"status":500,"detail":"boom"}`
			}
			if api.readBackStatus != 0 && len(api.puts) > 0 {
				status, body = api.readBackStatus, api.readBackBody
			}
			w.WriteHeader(status)
			if status == http.StatusOK {
				_, _ = w.Write(api.payload(t))
			} else {
				_, _ = w.Write([]byte(body))
			}
		case r.Method == http.MethodPut && r.URL.Path == "/environment/"+api.id+"/allowedTrafficSources":
			raw, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			var body map[string]any
			assert.NoError(t, json.Unmarshal(raw, &body))
			api.puts = append(api.puts, body)

			if api.save {
				api.stored = []map[string]any{}
				for _, s := range body["sources"].([]any) {
					entry := s.(map[string]any)
					if !api.drop[entry["id"].(string)] {
						api.stored = append(api.stored, sourceResponse(entry["kind"].(string), entry["id"].(string), true))
					}
				}
			}
			if api.hangUp {
				conn, _, err := w.(http.Hijacker).Hijack()
				require.NoError(t, err)
				_ = conn.Close()
				return
			}
			w.WriteHeader(api.putStatus)
			if api.putStatus == http.StatusOK {
				_, _ = w.Write(api.payload(t))
			} else {
				_, _ = w.Write([]byte(api.putBody))
			}
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	svc, err := services.New(services.WithQoveryRepository("test-token", "test", server.URL, server.Client()))
	require.NoError(t, err)
	return api, svc.AllowedTrafficSources
}

func (a *trafficSourcesAPI) payload(t *testing.T) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"cluster_id":                uuid.NewString(),
		"cluster_name":              "production",
		"isolation":                 map[string]any{"isolated": a.isolated, "state": "APPLIED", "reason": nil},
		"sources":                   a.stored,
		"removed_since_last_deploy": a.removed,
	})
	require.NoError(t, err)
	return raw
}

func (a *trafficSourcesAPI) store(sources ...map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stored = sources
}

func (a *trafficSourcesAPI) putBodies() []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]map[string]any(nil), a.puts...)
}

func sourceResponse(kind, id string, visible bool) map[string]any {
	return map[string]any{
		"kind": kind, "id": id, "name": nil, "visible": visible,
		"project_id": nil, "project_name": nil, "cluster_id": nil, "cluster_name": nil,
		"environment_count_on_cluster": nil, "state": "APPLIED", "reason": nil,
	}
}

func environmentPayloadFor(t *testing.T, id string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id":             id,
		"created_at":     "2026-12-21T10:00:00Z",
		"name":           "staging",
		"organization":   map[string]any{"id": uuid.NewString()},
		"project":        map[string]any{"id": uuid.NewString()},
		"cloud_provider": map[string]any{"provider": "AWS", "cluster": "eu-west-3"},
		"mode":           "DEVELOPMENT",
		"cluster_id":     uuid.NewString(),
	})
	require.NoError(t, err)
	return string(raw)
}

func refusalBody(t *testing.T, detail string, refusals ...map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"status": 400, "title": "Bad Request", "detail": detail, "errors": refusals})
	require.NoError(t, err)
	return string(raw)
}

func entry(kind, id string) environment.AllowedTrafficSource {
	return environment.AllowedTrafficSource{Kind: kind, ID: id}
}

func sentSources(body map[string]any) []environment.AllowedTrafficSource {
	var sent []environment.AllowedTrafficSource
	for _, s := range body["sources"].([]any) {
		e := s.(map[string]any)
		sent = append(sent, entry(e["kind"].(string), e["id"].(string)))
	}
	return sent
}

func TestAllowedTrafficSourcesService_GetKeepsEveryEntry(t *testing.T) {
	t.Parallel()

	api, svc := newTrafficSourcesAPI(t)
	hidden, project := uuid.NewString(), uuid.NewString()
	api.store(sourceResponse("ENVIRONMENT", hidden, false), sourceResponse("PROJECT", project, true))

	list, err := svc.Get(context.Background(), api.id)
	require.NoError(t, err)
	assert.Equal(t, []environment.AllowedTrafficSource{entry("ENVIRONMENT", hidden), entry("PROJECT", project)}, list.Sources, "an entry the token can't view is kept by kind and id")
	assert.True(t, list.Isolated)
}

// A kind, state or reason added to Qovery after this client fails the client's decode: the list is
// read from the body, so refresh and destroy keep working.
func TestAllowedTrafficSourcesService_GetReadsWhatTheClientCantDecode(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(map[string]any){
		"unknown_kind":   func(s map[string]any) { s["kind"] = "CLUSTER" },
		"unknown_state":  func(s map[string]any) { s["state"] = "SOMETHING_NEW" },
		"unknown_reason": func(s map[string]any) { s["reason"] = "SOMETHING_NEW" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			api, svc := newTrafficSourcesAPI(t)
			id := uuid.NewString()
			source := sourceResponse("ENVIRONMENT", id, true)
			change(source)
			api.store(source)
			api.removed = []map[string]any{{"kind": "PROJECT", "id": "p1", "name": nil, "visible": true}}

			list, err := svc.Get(context.Background(), api.id)
			require.NoError(t, err)
			require.Len(t, list.Sources, 1)
			assert.Equal(t, source["kind"], list.Sources[0].Kind)
			assert.Equal(t, id, list.Sources[0].ID)
			assert.Equal(t, []environment.AllowedTrafficSource{entry("PROJECT", "p1")}, list.RemovedSinceLastDeploy)
			assert.True(t, list.Isolated)
		})
	}
}

func TestAllowedTrafficSourcesService_GetGoneOnlyOnAConfirmed404(t *testing.T) {
	t.Parallel()

	t.Run("environment_404", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.getStatus, api.getBody = http.StatusNotFound, `{"status":404}`
		api.environmentStatus = http.StatusNotFound

		_, err := svc.Get(context.Background(), api.id)
		assert.True(t, apierrors.IsErrHTTPNotFound(err))
	})

	t.Run("environment_still_exists", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.getStatus, api.getBody = http.StatusNotFound, `{"status":404}`

		_, err := svc.Get(context.Background(), api.id)
		require.Error(t, err)
		assert.False(t, apierrors.IsErrHTTPNotFound(err), "the resource must stay in the state")
		assert.Contains(t, err.Error(), "while the environment still exists")
	})

	t.Run("environment_forbidden", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.getStatus, api.getBody = http.StatusNotFound, `{"status":404}`
		api.environmentStatus = http.StatusForbidden

		_, err := svc.Get(context.Background(), api.id)
		require.Error(t, err)
		assert.False(t, apierrors.IsErrHTTPNotFound(err))
	})
}

// assertForbidden checks the text of a 403: IP_NOT_ALLOWED names the caller's address, never a
// role, and leaves out client_ip; any other 403 is a role refusal.
func assertForbidden(t *testing.T, err error, ipNotAllowed, write bool) {
	t.Helper()
	require.Error(t, err)
	assert.False(t, apierrors.IsErrHTTPNotFound(err), "a 403 is never gone")
	var forbidden environment.AllowedTrafficSourcesForbiddenError
	require.True(t, errors.As(err, &forbidden), "%v", err)
	text := err.Error()
	if ipNotAllowed {
		assert.Contains(t, text, "This API token can't be used from the caller's IP address")
		assert.Contains(t, text, "This token can't be used from this address.")
		assert.Contains(t, text, "req-42")
		assert.NotContains(t, text, "203.0.113.7", "client_ip ends up in CI logs")
		assert.NotContains(t, strings.ToLower(text), "manager")
		assert.NotContains(t, strings.ToLower(text), "role")
	} else {
		assert.Contains(t, text, "its role doesn't allow it")
		assert.Contains(t, text, "Reading the list takes the Viewer permission on the environment and on its cluster")
		assert.Contains(t, text, "changing it also takes the Manager permission on the environment")
		assert.Contains(t, text, "Access denied")
		assert.NotContains(t, text, "IP address")
	}
	if write {
		assert.Contains(t, text, "Nothing was changed.")
	} else {
		assert.NotContains(t, text, "Nothing was changed", "only a refused write says so")
	}
}

func TestAllowedTrafficSourcesService_Forbidden(t *testing.T) {
	t.Parallel()

	for name, ipNotAllowed := range map[string]bool{"ip_not_allowed": true, "role": false} {
		body := roleRefusedBody
		if ipNotAllowed {
			body = ipNotAllowedBody
		}

		t.Run(name+"_get", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.getStatus, api.getBody = http.StatusForbidden, body

			_, err := svc.Get(context.Background(), api.id)
			assertForbidden(t, err, ipNotAllowed, false)
		})

		t.Run(name+"_create_read", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.getStatus, api.getBody = http.StatusForbidden, body

			write, err := svc.Create(context.Background(), api.id, []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())})
			assertForbidden(t, err, ipNotAllowed, false)
			assert.Nil(t, write.Recorded)
			assert.Empty(t, api.putBodies())
		})

		t.Run(name+"_create_write", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.putStatus, api.putBody, api.save = http.StatusForbidden, body, false

			write, err := svc.Create(context.Background(), api.id, []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())})
			assertForbidden(t, err, ipNotAllowed, true)
			assert.Nil(t, write.Recorded, "Create records nothing")
		})

		t.Run(name+"_update", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.putStatus, api.putBody, api.save = http.StatusForbidden, body, false

			write, err := svc.Set(context.Background(), api.id, []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())})
			assertForbidden(t, err, ipNotAllowed, true)
			assert.Nil(t, write.Recorded, "Update keeps the prior state")
		})

		t.Run(name+"_delete", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.putStatus, api.putBody, api.save = http.StatusForbidden, body, false

			_, err := svc.Clear(context.Background(), api.id)
			assertForbidden(t, err, ipNotAllowed, true)
		})
	}
}

func TestAllowedTrafficSourcesService_CreateWritesExactlyThePlan(t *testing.T) {
	t.Parallel()

	api, svc := newTrafficSourcesAPI(t)
	planned := []environment.AllowedTrafficSource{entry("ENVIRONMENT", uuid.NewString()), entry("PROJECT", uuid.NewString())}

	write, err := svc.Create(context.Background(), api.id, planned)
	require.NoError(t, err)
	require.Len(t, api.putBodies(), 1)
	assert.Equal(t, planned, sentSources(api.putBodies()[0]))
	require.NotNil(t, write.Recorded)
	assert.Equal(t, planned, write.Recorded.Sources)
	assert.Empty(t, write.Warnings)
}

func TestAllowedTrafficSourcesService_CreateOfAnEmptyListOverAnEmptyListSendsNothing(t *testing.T) {
	t.Parallel()

	for name, sources := range map[string][]environment.AllowedTrafficSource{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)

			write, err := svc.Create(context.Background(), api.id, sources)
			require.NoError(t, err)
			assert.Empty(t, api.putBodies())
			require.NotNil(t, write.Recorded)
			assert.Empty(t, write.Recorded.Sources)
		})
	}
}

func TestAllowedTrafficSourcesService_SetOfAnEmptyListSendsAnEmptyList(t *testing.T) {
	t.Parallel()

	for name, sources := range map[string][]environment.AllowedTrafficSource{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.store(sourceResponse("PROJECT", uuid.NewString(), true))

			_, err := svc.Set(context.Background(), api.id, sources)
			require.NoError(t, err)
			assert.Equal(t, []any{}, api.putBodies()[0]["sources"], "a null list would not clear")
		})
	}
}

func TestAllowedTrafficSourcesService_CreateOverAnExistingList(t *testing.T) {
	t.Parallel()
	existing := uuid.NewString()

	t.Run("different_list_is_refused", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.store(sourceResponse("ENVIRONMENT", existing, false))

		write, err := svc.Create(context.Background(), api.id, []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString()), entry("PROJECT", uuid.NewString())})
		var exist environment.AllowedTrafficSourcesExistError
		require.True(t, errors.As(err, &exist), "%v", err)
		assert.Contains(t, err.Error(), "terraform import")
		assert.Contains(t, err.Error(), "already holds 1 allowed traffic sources, which differ from the 2")
		assert.Nil(t, write.Recorded)
		assert.Empty(t, api.putBodies(), "nothing is written")
	})

	// A failed write over an equal list would taint the resource, and its replacement would drop
	// the entry the token can't view.
	t.Run("same_list_is_recorded_without_a_write", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.store(sourceResponse("ENVIRONMENT", existing, false))
		removed := uuid.NewString()
		api.removed = []map[string]any{{"kind": "PROJECT", "id": removed, "name": nil, "visible": true}}

		write, err := svc.Create(context.Background(), api.id, []environment.AllowedTrafficSource{entry("ENVIRONMENT", existing)})
		require.NoError(t, err)
		assert.Empty(t, api.putBodies(), "nothing is written")
		require.NotNil(t, write.Recorded)
		assert.Equal(t, []environment.AllowedTrafficSource{entry("ENVIRONMENT", existing)}, write.Recorded.Sources)
		require.Len(t, write.Warnings, 1, "the warnings of the list Qovery holds")
		assert.Contains(t, write.Warnings[0], "PROJECT "+removed)
	})
}

func TestAllowedTrafficSourcesService_SetSendsThePlanNeverMerged(t *testing.T) {
	t.Parallel()

	api, svc := newTrafficSourcesAPI(t)
	kept, removed, added := uuid.NewString(), uuid.NewString(), uuid.NewString()
	api.store(sourceResponse("ENVIRONMENT", kept, false), sourceResponse("PROJECT", removed, true))
	planned := []environment.AllowedTrafficSource{entry("ENVIRONMENT", kept), entry("PROJECT", added)}

	write, err := svc.Set(context.Background(), api.id, planned)
	require.NoError(t, err)
	assert.Equal(t, planned, sentSources(api.putBodies()[0]))
	assert.Equal(t, planned, write.Recorded.Sources)
}

// A planned entry Qovery doesn't keep, such as a source deleted meanwhile: the state takes the
// response, and the apply fails naming the entry.
func TestAllowedTrafficSourcesService_ResponseThatDiffersFromThePlan(t *testing.T) {
	t.Parallel()

	for name, write := range map[string]func(environment.AllowedTrafficSourcesService, string, []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error){
		"create": func(s environment.AllowedTrafficSourcesService, id string, p []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error) {
			return s.Create(context.Background(), id, p)
		},
		"update": func(s environment.AllowedTrafficSourcesService, id string, p []environment.AllowedTrafficSource) (environment.AllowedTrafficSourcesWrite, error) {
			return s.Set(context.Background(), id, p)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			kept, deleted := uuid.NewString(), uuid.NewString()
			api.drop = map[string]bool{deleted: true}

			result, err := write(svc, api.id, []environment.AllowedTrafficSource{entry("PROJECT", kept), entry("ENVIRONMENT", deleted)})
			var mismatch environment.AllowedTrafficSourcesMismatchError
			require.True(t, errors.As(err, &mismatch), "%v", err)
			assert.Contains(t, err.Error(), "ENVIRONMENT "+deleted)
			assert.Equal(t, []environment.AllowedTrafficSource{entry("PROJECT", kept)}, result.Recorded.Sources)
		})
	}
}

func TestAllowedTrafficSourcesService_Refusals(t *testing.T) {
	t.Parallel()
	source := uuid.NewString()

	testCases := map[string]struct {
		Body     string
		Contains []string
	}{
		"per_entry": {
			Body: refusalBody(t, "Some entries are refused",
				map[string]any{"code": "DIFFERENT_CLUSTER", "index": 3, "kind": "ENVIRONMENT", "id": source, "message": "The environment is on another cluster"},
				map[string]any{"code": "SOURCE_NOT_FOUND", "index": 0, "kind": "PROJECT", "id": "p1", "message": "No such source"},
			),
			Contains: []string{"ENVIRONMENT " + source + ": DIFFERENT_CLUSTER: The environment is on another cluster", "PROJECT p1: SOURCE_NOT_FOUND: No such source"},
		},
		"not_available_yet": {
			Body:     refusalBody(t, "Refused", map[string]any{"code": "NOT_AVAILABLE_YET", "index": nil, "kind": nil, "id": nil, "message": notAvailableYetMsg}),
			Contains: []string{"NOT_AVAILABLE_YET: " + notAvailableYetMsg + ". Nothing was saved, the removals included."},
		},
		"code_added_after_this_client": {
			Body:     refusalBody(t, "Refused", map[string]any{"code": "SOMETHING_NEW", "index": 0, "kind": "ENVIRONMENT", "id": source, "message": "New rule"}),
			Contains: []string{"ENVIRONMENT " + source + ": SOMETHING_NEW: New rule"},
		},
		"no_errors_uses_detail": {
			Body:     `{"status":400,"detail":"Malformed request"}`,
			Contains: []string{"Qovery refused the list: Malformed request. Nothing was saved."},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.putStatus, api.putBody, api.save = http.StatusBadRequest, tc.Body, false

			write, err := svc.Set(context.Background(), api.id, []environment.AllowedTrafficSource{entry("ENVIRONMENT", source)})
			var refused environment.AllowedTrafficSourcesRefusedError
			require.True(t, errors.As(err, &refused), "%v", err)
			for _, c := range tc.Contains {
				assert.Contains(t, err.Error(), c)
			}
			assert.Nil(t, write.Recorded, "nothing was saved")
		})
	}
}

func TestAllowedTrafficSourcesService_UnknownOutcomeOfACreate(t *testing.T) {
	t.Parallel()
	planned := []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())}

	for name, lose := range map[string]func(*trafficSourcesAPI){
		"500_after_save":  func(a *trafficSourcesAPI) { a.putStatus, a.putBody = http.StatusInternalServerError, `{"status":500}` },
		"connection_lost": func(a *trafficSourcesAPI) { a.hangUp = true },
	} {
		t.Run(name+"_saved", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			lose(api)

			write, err := svc.Create(context.Background(), api.id, planned)
			require.NoError(t, err, "a read-back equal to the plan doesn't taint the resource")
			assert.Equal(t, planned, write.Recorded.Sources)
			require.NotEmpty(t, write.Warnings)
			assert.Contains(t, write.Warnings[0], "was lost")
			assert.Contains(t, write.Warnings[0], "Qovery holds the list in the configuration")
			assert.NotContains(t, write.Warnings[0], "went through", "a list that already matched proves no write")
			assert.Len(t, api.putBodies(), 1, "a PUT is never sent twice")
		})

		t.Run(name+"_not_saved", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			lose(api)
			api.save = false

			write, err := svc.Create(context.Background(), api.id, planned)
			require.Error(t, err)
			require.NotNil(t, write.Recorded)
			assert.Empty(t, write.Recorded.Sources, "the state records what Qovery holds")
		})

		t.Run(name+"_read_back_fails", func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			lose(api)
			api.failGetsAfterPut = true

			write, err := svc.Create(context.Background(), api.id, planned)
			require.Error(t, err)
			require.NotNil(t, write.Recorded)
			assert.Equal(t, planned, write.Recorded.Sources, "the plan is tracked, so a destroy can clear it")
		})
	}
}

func TestAllowedTrafficSourcesService_UnknownOutcomeOfAnUpdate(t *testing.T) {
	t.Parallel()
	planned := []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())}

	t.Run("read_back_equals_the_plan", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.putStatus, api.putBody = http.StatusBadGateway, ``

		write, err := svc.Set(context.Background(), api.id, planned)
		require.NoError(t, err)
		assert.Equal(t, planned, write.Recorded.Sources)
	})

	t.Run("read_back_differs", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.putStatus, api.putBody, api.save = http.StatusInternalServerError, `{"status":500}`, false
		previous := uuid.NewString()
		api.store(sourceResponse("ENVIRONMENT", previous, true))

		write, err := svc.Set(context.Background(), api.id, planned)
		require.Error(t, err)
		assert.Equal(t, []environment.AllowedTrafficSource{entry("ENVIRONMENT", previous)}, write.Recorded.Sources)
	})

	t.Run("read_back_fails_keeps_the_prior_state", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.putStatus, api.putBody, api.failGetsAfterPut = http.StatusInternalServerError, `{"status":500}`, true

		write, err := svc.Set(context.Background(), api.id, planned)
		require.Error(t, err)
		assert.Nil(t, write.Recorded)
	})
}

// A 2xx whose body the client can't decode is a success read from the body, not an unknown outcome.
func TestAllowedTrafficSourcesService_SetReadsAResponseTheClientCantDecode(t *testing.T) {
	t.Parallel()
	api, svc := newTrafficSourcesAPI(t)
	api.isolated = true
	planned := []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())}
	api.removed = []map[string]any{{"kind": "NEW_KIND", "id": "x", "name": nil, "visible": true}}

	write, err := svc.Set(context.Background(), api.id, planned)
	require.NoError(t, err)
	assert.Equal(t, planned, write.Recorded.Sources)
	require.Len(t, write.Warnings, 1)
	assert.Contains(t, write.Warnings[0], "NEW_KIND x")
}

func TestAllowedTrafficSourcesService_Warnings(t *testing.T) {
	t.Parallel()
	planned := []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())}

	t.Run("removed_since_last_deploy", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		removed := uuid.NewString()
		api.removed = []map[string]any{{"kind": "ENVIRONMENT", "id": removed, "name": nil, "visible": true}}

		write, err := svc.Set(context.Background(), api.id, planned)
		require.NoError(t, err)
		require.Len(t, write.Warnings, 1)
		assert.Contains(t, write.Warnings[0], "ENVIRONMENT "+removed)
		assert.Contains(t, write.Warnings[0], "may still connect until its next successful deploy or restart")

		write, err = svc.Clear(context.Background(), api.id)
		require.NoError(t, err)
		require.Len(t, write.Warnings, 1, "a destroy warns too")
		assert.Contains(t, write.Warnings[0], "ENVIRONMENT "+removed)
	})

	t.Run("not_isolated", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.isolated = false

		write, err := svc.Create(context.Background(), api.id, planned)
		require.NoError(t, err)
		require.Len(t, write.Warnings, 1)
		assert.Contains(t, write.Warnings[0], "isn't isolated")

		write, err = svc.Create(context.Background(), api.id, planned)
		require.NoError(t, err)
		assert.Len(t, write.Warnings, 1)

		write, err = svc.Clear(context.Background(), api.id)
		require.NoError(t, err)
		assert.Empty(t, write.Warnings, "an emptied list on an environment that isn't isolated changes nothing")

		write, err = svc.Set(context.Background(), api.id, []environment.AllowedTrafficSource{})
		require.NoError(t, err)
		assert.Empty(t, write.Warnings, "an empty list has no effect whether the environment is isolated or not")
	})
}

func TestAllowedTrafficSourcesService_Clear(t *testing.T) {
	t.Parallel()

	t.Run("sends_an_empty_list", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.store(sourceResponse("ENVIRONMENT", uuid.NewString(), false))

		_, err := svc.Clear(context.Background(), api.id)
		require.NoError(t, err)
		assert.Equal(t, []any{}, api.putBodies()[0]["sources"])
	})

	t.Run("environment_gone", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.putStatus, api.putBody, api.save = http.StatusNotFound, `{"status":404}`, false
		api.environmentStatus = http.StatusNotFound

		_, err := svc.Clear(context.Background(), api.id)
		require.NoError(t, err)
	})

	t.Run("route_404_while_the_environment_exists", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.putStatus, api.putBody, api.save = http.StatusNotFound, `{"status":404}`, false

		_, err := svc.Clear(context.Background(), api.id)
		require.Error(t, err)
		assert.False(t, apierrors.IsErrHTTPNotFound(err))
	})

	t.Run("unknown_outcome_with_an_empty_read_back", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.store(sourceResponse("ENVIRONMENT", uuid.NewString(), false))
		api.putStatus, api.putBody = http.StatusInternalServerError, `{"status":500}`

		write, err := svc.Clear(context.Background(), api.id)
		require.NoError(t, err)
		require.NotEmpty(t, write.Warnings)
		assert.Contains(t, write.Warnings[0], "Qovery holds an empty list")
	})

	t.Run("unknown_outcome_with_entries_left", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		left := uuid.NewString()
		api.store(sourceResponse("ENVIRONMENT", left, false))
		api.putStatus, api.putBody, api.save = http.StatusInternalServerError, `{"status":500}`, false

		_, err := svc.Clear(context.Background(), api.id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ENVIRONMENT "+left)
	})

	t.Run("unknown_outcome_with_a_failed_read_back", func(t *testing.T) {
		t.Parallel()
		api, svc := newTrafficSourcesAPI(t)
		api.putStatus, api.putBody, api.failGetsAfterPut = http.StatusInternalServerError, `{"status":500}`, true

		_, err := svc.Clear(context.Background(), api.id)
		require.Error(t, err)
	})
}

func TestAllowedTrafficSourcesService_RefusesAnInvalidEnvironmentID(t *testing.T) {
	t.Parallel()
	_, svc := newTrafficSourcesAPI(t)

	_, err := svc.Get(context.Background(), "not-a-uuid")
	require.Error(t, err)
	_, err = svc.Create(context.Background(), "not-a-uuid", nil)
	require.Error(t, err)
	_, err = svc.Set(context.Background(), "not-a-uuid", nil)
	require.Error(t, err)
	_, err = svc.Clear(context.Background(), "not-a-uuid")
	require.Error(t, err)
}

// A read-back refused with a 403 follows a write whose outcome is unknown: the message never says
// that nothing was changed.
func TestAllowedTrafficSourcesService_ForbiddenReadBackAfterAnUnknownOutcome(t *testing.T) {
	t.Parallel()
	planned := []environment.AllowedTrafficSource{entry("PROJECT", uuid.NewString())}

	for name, write := range map[string]func(environment.AllowedTrafficSourcesService, string) error{
		"create": func(s environment.AllowedTrafficSourcesService, id string) error {
			_, err := s.Create(context.Background(), id, planned)
			return err
		},
		"update": func(s environment.AllowedTrafficSourcesService, id string) error {
			_, err := s.Set(context.Background(), id, planned)
			return err
		},
		"delete": func(s environment.AllowedTrafficSourcesService, id string) error {
			_, err := s.Clear(context.Background(), id)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTrafficSourcesAPI(t)
			api.putStatus, api.putBody = http.StatusInternalServerError, `{"status":500}`
			api.readBackStatus, api.readBackBody = http.StatusForbidden, ipNotAllowedBody

			err := write(svc, api.id)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "the outcome of the write is unknown")
			assert.Contains(t, err.Error(), "can't be used from the caller's IP address")
			assert.NotContains(t, err.Error(), "Nothing was changed")
		})
	}
}
