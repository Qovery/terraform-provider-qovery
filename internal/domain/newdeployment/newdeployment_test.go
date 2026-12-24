package newdeployment

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldFailWhenCreatingNewIncoherentDeployment(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName           string
		Params             NewDeploymentParams
		ExpectedError      error
		ExpectedDeployment *Deployment
	}{
		{
			TestName: "should_fail_with_no_environment_id",
			Params: NewDeploymentParams{
				DesiredState: "RUNNING",
			},
			ExpectedError:      ErrInvalidEnvironmentIdParam,
			ExpectedDeployment: nil,
		},
		{
			TestName: "should_fail_with_wrong_desired_state",
			Params: NewDeploymentParams{
				DesiredState: "WRONG_DESIRED_STATE",
			},
			ExpectedError:      ErrInvalidDeployment,
			ExpectedDeployment: nil,
		},
		{
			TestName: "should_fail_with_wrong_environment_id",
			Params: NewDeploymentParams{
				EnvironmentID: "WRONG_UUID",
				DesiredState:  "RUNNING",
			},
			ExpectedError:      ErrInvalidEnvironmentIdParam,
			ExpectedDeployment: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			deployment, err := NewDeployment(tc.Params)
			assert.NotNil(t, err)
			assert.ErrorContains(t, err, tc.ExpectedError.Error())
			assert.Nil(t, deployment)
		})
	}
}

func TestShouldCreateNewEnvironmentDeployment(t *testing.T) {
	t.Run("should_create_environment_deployment", func(t *testing.T) {
		params := NewDeploymentParams{
			EnvironmentID: uuid.NewString(),
			DesiredState:  "RUNNING",
		}

		deployment, err := NewDeployment(params)

		expectedEnvironmentID, _ := uuid.Parse(params.EnvironmentID)

		assert.NoError(t, err)
		assert.NotNil(t, deployment)
		assert.Equal(t, &expectedEnvironmentID, deployment.EnvironmentID)
		assert.Equal(t, RUNNING, deployment.DesiredState)
	})
}

// The network isolation guide derives `version` from a list with Terraform's
// uuidv5("oid", jsonencode(...)). terraformUUIDv5 is what Terraform 1.14 returns for listJSON.
func TestNewDeploymentAcceptsAVersionDerivedWithUUIDv5(t *testing.T) {
	t.Parallel()
	const (
		listJSON          = `[{"id":"0d8e6c4a-2b1f-4e3d-9c7a-5b8f1e2d3c4a","kind":"PROJECT"},{"id":"5f0c3a9e-b4d2-4c1e-a8f7-3e6b9d0c2a1f","kind":"ENVIRONMENT"}]`
		terraformUUIDv5   = "0d2d37fc-dbc8-5a10-82bb-f55104c095bc"
		terraformSHA1Hash = "764eff9b5b785c03345f913a57c23393e4bc06d5"
	)
	assert.Equal(t, terraformUUIDv5, uuid.NewSHA1(uuid.NameSpaceOID, []byte(listJSON)).String())

	version := terraformUUIDv5
	deployment, err := NewDeployment(NewDeploymentParams{EnvironmentID: uuid.NewString(), Version: &version, DesiredState: "RUNNING"})
	require.NoError(t, err)
	require.NotNil(t, deployment.Version)
	assert.Equal(t, terraformUUIDv5, deployment.Version.String())

	hash := terraformSHA1Hash
	_, err = NewDeployment(NewDeploymentParams{EnvironmentID: uuid.NewString(), Version: &hash, DesiredState: "RUNNING"})
	assert.ErrorContains(t, err, ErrInvalidVersionParam.Error(), "a sha1 digest is no UUID")
}
