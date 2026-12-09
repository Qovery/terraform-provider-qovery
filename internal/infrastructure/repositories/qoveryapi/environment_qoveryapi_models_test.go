package qoveryapi

import (
	"testing"
	"time"

	"github.com/AlekSi/pointer"
	"github.com/brianvoe/gofakeit/v6"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
)

func TestNewDomainEnvironmentFromQovery(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName      string
		Environment   *qovery.Environment
		ExpectedError error
	}{
		{
			TestName:      "fail_with_nil_environment",
			Environment:   nil,
			ExpectedError: environment.ErrNilEnvironment,
		},
		{
			TestName: "success",
			Environment: &qovery.Environment{
				Id: gofakeit.UUID(),
				Project: qovery.ReferenceObject{
					Id: gofakeit.UUID(),
				},
				ClusterId: gofakeit.UUID(),
				Name:      gofakeit.Name(),
				Mode:      qovery.ENVIRONMENTMODEENUM_DEVELOPMENT,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			env, err := newDomainEnvironmentFromQovery(tc.Environment)
			if tc.ExpectedError != nil {
				assert.ErrorContains(t, err, tc.ExpectedError.Error())
				assert.Nil(t, env)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, env)
			assert.True(t, env.IsValid())
			assert.Equal(t, tc.Environment.Id, env.ID.String())
			assert.Equal(t, tc.Environment.ClusterId, env.ClusterID.String())
			assert.Equal(t, tc.Environment.Project.Id, env.ProjectID.String())
			assert.Equal(t, tc.Environment.Name, env.Name)
			assert.Equal(t, string(tc.Environment.Mode), env.Mode.String())
		})
	}
}

func TestNewQoveryCreateEnvironmentRequestFromDomain(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName      string
		Request       environment.CreateRepositoryRequest
		ExpectedError error
	}{
		{
			TestName: "fail_invalid_mode",
			Request: environment.CreateRepositoryRequest{
				Name:      gofakeit.Name(),
				ClusterID: new(gofakeit.UUID()),
				Mode:      pointer.To(environment.ModePreview),
			},
			ExpectedError: environment.ErrInvalidModeParam,
		},
		{
			TestName: "success_without_cluster_id",
			Request: environment.CreateRepositoryRequest{
				Name: gofakeit.Name(),
				Mode: pointer.To(environment.ModeDevelopment),
			},
		},
		{
			TestName: "success_without_mode",
			Request: environment.CreateRepositoryRequest{
				Name:      gofakeit.Name(),
				ClusterID: new(gofakeit.UUID()),
			},
		},
		{
			TestName: "success",
			Request: environment.CreateRepositoryRequest{
				Name:      gofakeit.Name(),
				ClusterID: new(gofakeit.UUID()),
				Mode:      pointer.To(environment.ModeDevelopment),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			req, err := newQoveryCreateEnvironmentRequestFromDomain(tc.Request)
			if tc.ExpectedError != nil {
				assert.ErrorContains(t, err, tc.ExpectedError.Error())
				assert.Nil(t, req)
				return
			}

			assert.Equal(t, tc.Request.Name, req.Name)
			assert.Equal(t, tc.Request.ClusterID, req.Cluster)
			if tc.Request.Mode == nil {
				assert.Nil(t, req.Mode)
			} else {
				assert.Equal(t, tc.Request.Mode.String(), string(*req.Mode))
			}
		})
	}
}

func TestNewQoveryEnvironmentEditRequestFromDomain(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		TestName      string
		Request       environment.UpdateRepositoryRequest
		ExpectedError error
	}{
		{
			TestName: "fail_invalid_mode",
			Request: environment.UpdateRepositoryRequest{
				Mode: pointer.To(environment.ModePreview),
			},
			ExpectedError: environment.ErrInvalidModeParam,
		},
		{
			TestName: "success_without_name",
			Request: environment.UpdateRepositoryRequest{
				Mode: pointer.To(environment.ModeDevelopment),
			},
		},
		{
			TestName: "success_without_mode",
			Request: environment.UpdateRepositoryRequest{
				Name: new(gofakeit.Name()),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			req, err := newQoveryEnvironmentEditRequestFromDomain(tc.Request)
			if tc.ExpectedError != nil {
				assert.ErrorContains(t, err, tc.ExpectedError.Error())
				assert.Nil(t, req)
				return
			}

			assert.Equal(t, tc.Request.Name, req.Name)
			if tc.Request.Mode == nil {
				assert.Nil(t, req.Mode)
			} else {
				assert.Equal(t, tc.Request.Mode.String(), string(*req.Mode))
			}
		})
	}
}

func TestNewQoveryEnvironmentDeploymentRuleEditRequest(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	stop := time.Date(2026, 1, 1, 19, 30, 0, 0, time.UTC)
	weekdays := []qovery.WeekdayEnum{qovery.WEEKDAYENUM_MONDAY, qovery.WEEKDAYENUM_TUESDAY}

	testCases := []struct {
		TestName        string
		Rule            qovery.EnvironmentDeploymentRule
		OnDemandPreview bool
		ExpectNil       bool
	}{
		{
			TestName:        "copies_every_other_field",
			Rule:            qovery.EnvironmentDeploymentRule{Id: gofakeit.UUID(), OnDemandPreview: pointer.ToBool(false), AutoStop: pointer.ToBool(true), AutoPreview: pointer.ToBool(true), Timezone: "UTC", StartTime: start, StopTime: stop, Weekdays: weekdays},
			OnDemandPreview: true,
		},
		{
			TestName:        "nil_fields_stay_nil",
			Rule:            qovery.EnvironmentDeploymentRule{Id: gofakeit.UUID(), OnDemandPreview: pointer.ToBool(true), Timezone: "UTC", StartTime: start, StopTime: stop, Weekdays: weekdays},
			OnDemandPreview: false,
		},
		{
			TestName:        "unchanged_value_writes_nothing",
			Rule:            qovery.EnvironmentDeploymentRule{Id: gofakeit.UUID(), OnDemandPreview: pointer.ToBool(true), AutoStop: pointer.ToBool(true), Timezone: "UTC", StartTime: start, StopTime: stop, Weekdays: weekdays},
			OnDemandPreview: true,
			ExpectNil:       true,
		},
		{
			TestName:        "absent_value_reads_as_false",
			Rule:            qovery.EnvironmentDeploymentRule{Id: gofakeit.UUID(), Timezone: "UTC", StartTime: start, StopTime: stop, Weekdays: weekdays},
			OnDemandPreview: false,
			ExpectNil:       true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			req := newQoveryEnvironmentDeploymentRuleEditRequest(&tc.Rule, tc.OnDemandPreview)
			if tc.ExpectNil {
				assert.Nil(t, req)
				return
			}

			require.NotNil(t, req)
			assert.Equal(t, qovery.EnvironmentDeploymentRuleEditRequest{
				OnDemandPreview: pointer.ToBool(tc.OnDemandPreview),
				AutoPreview:     tc.Rule.AutoPreview,
				AutoStop:        tc.Rule.AutoStop,
				Timezone:        tc.Rule.Timezone,
				StartTime:       tc.Rule.StartTime,
				StopTime:        tc.Rule.StopTime,
				Weekdays:        tc.Rule.Weekdays,
			}, *req)
		})
	}
}
