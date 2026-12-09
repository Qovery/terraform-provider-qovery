//go:build unit

package services_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/AlekSi/pointer"
	"github.com/google/uuid"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/application/services"
	servicemocks "github.com/qovery/terraform-provider-qovery/internal/application/services/mocks_test"
	"github.com/qovery/terraform-provider-qovery/internal/domain/apierrors"
	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/secret"
	"github.com/qovery/terraform-provider-qovery/internal/domain/variable"
	repomocks "github.com/qovery/terraform-provider-qovery/internal/infrastructure/repositories/mocks_test"
)

func newEnvironmentFixture(t *testing.T) *environment.Environment {
	t.Helper()
	env, err := environment.NewEnvironment(environment.NewEnvironmentParams{
		EnvironmentID: uuid.NewString(),
		ProjectID:     uuid.NewString(),
		ClusterID:     uuid.NewString(),
		Name:          "staging",
		Mode:          environment.ModeDevelopment.String(),
	})
	require.NoError(t, err)
	return env
}

// newEnvironmentServiceWith builds the service over repository, with variables, secrets and
// external secrets that succeed and hold nothing.
func newEnvironmentServiceWith(t *testing.T, repository *repomocks.EnvironmentRepository, environmentID string) environment.Service {
	t.Helper()

	variableService := &servicemocks.VariableService{}
	variableService.On("Update", mock.Anything, environmentID, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(variable.Variables{}, nil)
	variableService.On("List", mock.Anything, environmentID).Return(variable.Variables{}, nil)

	secretService := &servicemocks.SecretService{}
	secretService.On("Update", mock.Anything, environmentID, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(secret.Secrets{}, nil)
	secretService.On("List", mock.Anything, environmentID).Return(secret.Secrets{}, nil)

	service, err := services.NewEnvironmentService(
		repository,
		&servicemocks.DeploymentService{},
		variableService,
		secretService,
		stubExternalSecretRepository{},
		stubExternalSecretFileRepository{},
	)
	require.NoError(t, err)
	return service
}

func TestEnvironmentService_Create_SetsOnDemandPreview(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName  string
		Requested *bool
		Expected  bool
	}{
		{TestName: "undeclared_writes_false", Requested: nil, Expected: false},
		{TestName: "false_writes_false", Requested: pointer.ToBool(false), Expected: false},
		{TestName: "true_writes_true", Requested: pointer.ToBool(true), Expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			created := newEnvironmentFixture(t)
			projectID := created.ProjectID.String()
			environmentID := created.ID.String()

			repository := &repomocks.EnvironmentRepository{}
			repository.On("Create", mock.Anything, projectID, mock.Anything).Return(created, nil)
			repository.On("SetOnDemandPreview", mock.Anything, environmentID, tc.Expected).Return(nil).Once()

			env, err := newEnvironmentServiceWith(t, repository, environmentID).Create(context.Background(), projectID, environment.CreateServiceRequest{
				EnvironmentCreateRequest: environment.CreateRepositoryRequest{Name: created.Name},
				OnDemandPreview:          tc.Requested,
			})

			require.NoError(t, err)
			require.NotNil(t, env.OnDemandPreview)
			assert.Equal(t, tc.Expected, *env.OnDemandPreview)
			repository.AssertExpectations(t)
		})
	}
}

func TestEnvironmentService_Create_ReturnsCreatedEnvironmentWhenOnDemandPreviewWriteFails(t *testing.T) {
	t.Parallel()

	created := newEnvironmentFixture(t)
	projectID := created.ProjectID.String()
	environmentID := created.ID.String()
	ruleErr := errors.New("Invalid deployment rule config")

	repository := &repomocks.EnvironmentRepository{}
	repository.On("Create", mock.Anything, projectID, mock.Anything).Return(created, nil)
	repository.On("SetOnDemandPreview", mock.Anything, environmentID, true).Return(ruleErr)

	env, err := newEnvironmentServiceWith(t, repository, environmentID).Create(context.Background(), projectID, environment.CreateServiceRequest{
		EnvironmentCreateRequest: environment.CreateRepositoryRequest{Name: created.Name},
		OnDemandPreview:          pointer.ToBool(true),
	})

	assert.ErrorContains(t, err, ruleErr.Error())
	require.NotNil(t, env, "the environment exists in Qovery, it must be returned so its id reaches the state")
	assert.Equal(t, created.ID, env.ID)
}

func TestEnvironmentService_Update_OnDemandPreview(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName  string
		Requested *bool
		APIValue  bool
		Expected  bool
	}{
		{TestName: "undeclared_never_writes_and_keeps_true", Requested: nil, APIValue: true, Expected: true},
		{TestName: "undeclared_never_writes_and_keeps_false", Requested: nil, APIValue: false, Expected: false},
		{TestName: "declared_true_is_written", Requested: pointer.ToBool(true), Expected: true},
		{TestName: "declared_false_is_written", Requested: pointer.ToBool(false), Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			existing := newEnvironmentFixture(t)
			environmentID := existing.ID.String()

			repository := &repomocks.EnvironmentRepository{}
			repository.On("Update", mock.Anything, environmentID, mock.Anything).Return(existing, nil)
			if tc.Requested == nil {
				repository.On("GetOnDemandPreview", mock.Anything, environmentID).Return(tc.APIValue, nil).Once()
			} else {
				repository.On("SetOnDemandPreview", mock.Anything, environmentID, tc.Expected).Return(nil).Once()
			}

			env, err := newEnvironmentServiceWith(t, repository, environmentID).Update(context.Background(), environmentID, environment.UpdateServiceRequest{
				OnDemandPreview: tc.Requested,
			})

			require.NoError(t, err)
			require.NotNil(t, env.OnDemandPreview)
			assert.Equal(t, tc.Expected, *env.OnDemandPreview)
			repository.AssertExpectations(t)
			if tc.Requested == nil {
				repository.AssertNotCalled(t, "SetOnDemandPreview", mock.Anything, mock.Anything, mock.Anything)
			} else {
				repository.AssertNotCalled(t, "GetOnDemandPreview", mock.Anything, mock.Anything)
			}
		})
	}
}

// A 403 on the rule read counts as not-found in apierrors: it must not remove the environment from the state.
func TestEnvironmentService_Get_RuleReadFailureIsNotNotFound(t *testing.T) {
	t.Parallel()

	existing := newEnvironmentFixture(t)
	environmentID := existing.ID.String()
	ruleErr := apierrors.NewReadAPIError(apierrors.APIResourceEnvironmentDeploymentRule, environmentID, &http.Response{StatusCode: http.StatusForbidden, Status: "403 Forbidden"}, errors.New("403 Forbidden"))
	require.True(t, apierrors.IsErrNotFound(ruleErr))

	repository := &repomocks.EnvironmentRepository{}
	repository.On("Get", mock.Anything, environmentID).Return(existing, nil)
	repository.On("GetOnDemandPreview", mock.Anything, environmentID).Return(false, ruleErr)

	env, err := newEnvironmentServiceWith(t, repository, environmentID).Get(context.Background(), environmentID)

	assert.Nil(t, env)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "environment deployment rule")
	assert.False(t, apierrors.IsErrNotFound(err))
}

func TestEnvironmentService_Get_ReadsOnDemandPreview(t *testing.T) {
	t.Parallel()

	existing := newEnvironmentFixture(t)
	environmentID := existing.ID.String()

	repository := &repomocks.EnvironmentRepository{}
	repository.On("Get", mock.Anything, environmentID).Return(existing, nil)
	repository.On("GetOnDemandPreview", mock.Anything, environmentID).Return(true, nil)

	env, err := newEnvironmentServiceWith(t, repository, environmentID).Get(context.Background(), environmentID)

	require.NoError(t, err)
	require.NotNil(t, env.OnDemandPreview)
	assert.True(t, *env.OnDemandPreview)
}
