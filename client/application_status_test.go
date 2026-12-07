//go:build unit && !integration
// +build unit,!integration

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/client/apierrors"
)

// TestClient_getApplicationStatus pins that the application status is read from the service
// status route, that READY reads as STOPPED, and that an API failure is a read error.
func TestClient_getApplicationStatus(t *testing.T) {
	t.Parallel()

	const applicationID = "application-1"

	testCases := []struct {
		TestName      string
		Status        int
		State         qovery.StateEnum
		ExpectedState qovery.StateEnum
		ExpectError   bool
	}{
		{
			TestName:      "ready_reads_as_stopped",
			Status:        http.StatusOK,
			State:         qovery.STATEENUM_READY,
			ExpectedState: qovery.STATEENUM_STOPPED,
		},
		{
			TestName:      "deployed_is_kept",
			Status:        http.StatusOK,
			State:         qovery.STATEENUM_DEPLOYED,
			ExpectedState: qovery.STATEENUM_DEPLOYED,
		},
		{
			TestName:    "not_found_is_a_read_error",
			Status:      http.StatusNotFound,
			ExpectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			var (
				mu           sync.Mutex
				method, path string
			)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				method, path = r.Method, r.URL.Path
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.Status)
				if tc.ExpectError {
					_, _ = w.Write([]byte(`{"message":"service not found"}`))
					return
				}
				_, _ = fmt.Fprintf(w, `{"id":%q,"state":%q,"service_deployment_status":"UP_TO_DATE","is_part_last_deployment":true,`+
					`"status_details":{"action":"DEPLOY","status":"SUCCESS","sub_action":"NONE"},"deployment_request_id":null,"deployment_requests_count":0}`,
					applicationID, tc.State)
			}))
			t.Cleanup(server.Close)

			c := New("token", "test", server.URL, newTestHTTPClient())
			got, apiErr := c.getApplicationStatus(context.Background(), applicationID)

			mu.Lock()
			assert.Equal(t, http.MethodGet, method)
			assert.Equal(t, "/service/"+applicationID+"/status", path)
			mu.Unlock()
			if tc.ExpectError {
				require.NotNil(t, apiErr)
				assert.Nil(t, got)
				assert.Equal(t, "Error on application status read", apiErr.Summary())
				assert.True(t, apierrors.IsNotFound(apiErr))
				return
			}
			require.Nil(t, apiErr)
			assert.Equal(t, tc.ExpectedState, got.State)
		})
	}
}
