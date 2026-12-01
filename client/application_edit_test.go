//go:build unit && !integration
// +build unit,!integration

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// appliedFlags are the auto_preview and auto_deploy q-core stores after one edit.
type appliedFlags struct {
	autoPreview bool
	autoDeploy  bool
}

func TestEditApplication_ReappliesFlagsResetBySwitch(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName       string
		SwitchesSource bool
		AutoPreview    bool
		AutoDeploy     bool
		Applied        []appliedFlags
		ExpectEdits    int
	}{
		{
			TestName:       "switch_resetting_auto_preview_sends_the_edit_again",
			SwitchesSource: true,
			AutoPreview:    true,
			Applied:        []appliedFlags{{autoPreview: false}, {autoPreview: true}},
			ExpectEdits:    2,
		},
		{
			TestName:       "switch_resetting_auto_deploy_sends_the_edit_again",
			SwitchesSource: true,
			AutoDeploy:     true,
			Applied:        []appliedFlags{{autoDeploy: false}, {autoDeploy: true}},
			ExpectEdits:    2,
		},
		{
			TestName:       "switch_with_auto_preview_false_sends_one_edit",
			SwitchesSource: true,
			Applied:        []appliedFlags{{}},
			ExpectEdits:    1,
		},
		{
			TestName:    "edit_without_switch_sends_one_edit",
			AutoPreview: true,
			Applied:     []appliedFlags{{autoPreview: false}},
			ExpectEdits: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var edits []json.RawMessage
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if !assert.Equal(t, http.MethodPut, r.Method) || !assert.Less(t, len(edits), len(tc.Applied), "unexpected edit") {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				var body json.RawMessage
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				applied := tc.Applied[len(edits)]
				edits = append(edits, body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"id":"application-id","created_at":"2026-12-01T00:00:00Z","environment":{"id":"environment-id"},`+
					`"name":"api","healthchecks":{},"icon_uri":"app://qovery-console/application","service_type":"APPLICATION",`+
					`"auto_preview":%t,"auto_deploy":%t,`+
					`"storage":[{"id":"volume-id","type":"FAST_SSD","size":10,"mount_point":"/data"}],`+
					`"ports":[{"id":"port-id","internal_port":8080,"publicly_accessible":false,"protocol":"HTTP"}]}`,
					applied.autoPreview, applied.autoDeploy)
			}))
			defer server.Close()

			request := qovery.ApplicationEditRequest{
				Name:        new("api"),
				AutoPreview: new(tc.AutoPreview),
				AutoDeploy:  *qovery.NewNullableBool(new(tc.AutoDeploy)),
				Storage:     []qovery.ServiceStorageRequestStorageInner{{Type: qovery.STORAGETYPEENUM_FAST_SSD, Size: 10, MountPoint: "/data"}},
				Ports:       []qovery.ServicePort{{InternalPort: 8080, Protocol: qovery.PORTPROTOCOLENUM_HTTP}},
			}
			client := New("token", "test", server.URL, newTestHTTPClient())
			application, apiErr := client.editApplication(context.Background(), "application-id", request, tc.SwitchesSource)
			require.Nil(t, apiErr)

			require.Len(t, edits, tc.ExpectEdits)
			sent, err := json.Marshal(request)
			require.NoError(t, err)
			assert.JSONEq(t, string(sent), string(edits[0]), "the first edit is the request as built")
			last := tc.Applied[tc.ExpectEdits-1]
			assert.Equal(t, last.autoPreview, application.GetAutoPreview())
			assert.Equal(t, last.autoDeploy, application.GetAutoDeploy())
			if tc.ExpectEdits == 1 {
				return
			}

			var again struct {
				AutoPreview bool `json:"auto_preview"`
				AutoDeploy  bool `json:"auto_deploy"`
				Storage     []struct {
					ID string `json:"id"`
				} `json:"storage"`
				Ports []struct {
					ID string `json:"id"`
				} `json:"ports"`
			}
			require.NoError(t, json.Unmarshal(edits[1], &again))
			assert.Equal(t, tc.AutoPreview, again.AutoPreview)
			assert.Equal(t, tc.AutoDeploy, again.AutoDeploy)
			require.Len(t, again.Storage, 1)
			assert.Equal(t, "volume-id", again.Storage[0].ID, "the volume the first edit created keeps its id")
			require.Len(t, again.Ports, 1)
			assert.Equal(t, "port-id", again.Ports[0].ID, "the port the first edit created keeps its id")
		})
	}
}
