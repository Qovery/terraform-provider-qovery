//go:build unit && !integration

package client

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The kubeconfig endpoint only produces application/x-yaml: a request that asks for JSON gets no
// kubeconfig back.
func TestGetClusterKubeconfigAsksForYAML(t *testing.T) {
	t.Parallel()

	const kubeconfig = "apiVersion: v1\nkind: Config\n"

	testCases := []struct {
		TestName       string
		Host           string
		Status         int
		Body           string
		ExpectedConfig string
		ExpectError    string
	}{
		{TestName: "returns_the_yaml_as_is", Status: http.StatusOK, Body: kubeconfig, ExpectedConfig: kubeconfig},
		{TestName: "host_with_a_trailing_slash", Host: "https://api.qovery.test/", Status: http.StatusOK, Body: kubeconfig, ExpectedConfig: kubeconfig},
		{TestName: "not_found_is_an_error", Status: http.StatusNotFound, Body: `{"status":404,"detail":"kubeconfig not found"}`, ExpectError: "kubeconfig not found"},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			host := tc.Host
			if host == "" {
				host = "https://api.qovery.test"
			}
			c := New("token", "test", host, newTestHTTPClient())
			c.api.GetConfig().HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/organization/org-id/cluster/cluster-id/kubeconfig", r.URL.Path)
				assert.Equal(t, "application/x-yaml", r.Header.Get("Accept"))
				assert.Equal(t, "Token token", r.Header.Get("Authorization"))
				assert.Equal(t, "Terraform provider test", r.Header.Get("User-Agent"))

				return &http.Response{
					StatusCode: tc.Status,
					Status:     http.StatusText(tc.Status),
					Header:     http.Header{"Content-Type": []string{"application/x-yaml"}},
					Body:       io.NopCloser(bytes.NewBufferString(tc.Body)),
					Request:    r,
				}, nil
			})}

			got, apiErr := c.GetClusterKubeconfig(context.Background(), "org-id", "cluster-id")

			if tc.ExpectError != "" {
				require.NotNil(t, apiErr)
				assert.Contains(t, apiErr.Detail(), tc.ExpectError)
				assert.Empty(t, got)
				return
			}
			require.Nil(t, apiErr)
			assert.Equal(t, tc.ExpectedConfig, got)
		})
	}
}
