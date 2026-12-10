//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/qovery/qovery-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/internal/domain/autoscaling"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
)

// The data source shares the Job model with the resource, so the keda attribute, at any nesting
// level, must be in both schemas or every read fails at runtime.
func TestJobSchemasMatchTheModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	resourceResp := &resource.SchemaResponse{}
	jobResource{}.Schema(ctx, resource.SchemaRequest{}, resourceResp)
	require.False(t, resourceResp.Diagnostics.HasError())
	assertModelMatchesObjectType(t, "resource.", reflect.TypeFor[Job](), resourceResp.Schema.Type())

	dataSourceResp := &datasource.SchemaResponse{}
	jobDataSource{}.Schema(ctx, datasource.SchemaRequest{}, dataSourceResp)
	require.False(t, dataSourceResp.Diagnostics.HasError())
	assertModelMatchesObjectType(t, "data_source.", reflect.TypeFor[Job](), dataSourceResp.Schema.Type())
}

func testKedaScaler(id, triggerAuthName string) autoscaling.Scaler {
	return autoscaling.Scaler{
		ID:          id,
		ScalerType:  "rabbitmq",
		Enabled:     true,
		Role:        autoscaling.RolePrimary,
		Config:      autoscaling.Config{ConfigYAML: "metadata:\n  queueName: " + id + "\n"},
		TriggerAuth: &autoscaling.TriggerAuth{Name: triggerAuthName, ConfigYAML: new("secretTargetRef: []\n")},
	}
}

func TestJobScheduleKedaRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("unset_settings_stay_null", func(t *testing.T) {
		t.Parallel()

		domain := job.JobScheduleKeda{
			Command:                execution_command.ExecutionCommand{Arguments: []string{}},
			PollingIntervalSeconds: new(int32(30)),
			MaxReplicaCount:        3,
			Scalers:                []autoscaling.Scaler{testKedaScaler("a", "generated-a")},
		}

		model := JobScheduleKedaFromDomainJobScheduleKeda(domain, nil)

		assert.Equal(t, types.Int64Value(30), model.PollingIntervalSeconds)
		assert.Equal(t, types.Int64Value(3), model.MaxReplicaCount)
		assert.True(t, model.MinReplicaCount.IsNull())
		assert.True(t, model.SuccessfulJobsHistoryLimit.IsNull())
		assert.True(t, model.FailedJobsHistoryLimit.IsNull())
		assert.True(t, model.ScalingStrategy.IsNull())
		assert.True(t, model.MultipleScalersCalculation.IsNull())
		assert.True(t, model.Command.Entrypoint.IsNull())
		assert.Nil(t, model.Command.Arguments, "no arguments with no prior stays null")

		back := model.toUpsertRequest()
		assert.Equal(t, domain.PollingIntervalSeconds, back.PollingIntervalSeconds)
		assert.Equal(t, domain.MaxReplicaCount, back.MaxReplicaCount)
		assert.Nil(t, back.MinReplicaCount)
		assert.Nil(t, back.ScalingStrategy)
		assert.Nil(t, back.MultipleScalersCalculation)
		assert.Equal(t, domain.Scalers, back.Scalers)
	})

	t.Run("every_setting_round_trips", func(t *testing.T) {
		t.Parallel()

		domain := job.JobScheduleKeda{
			Command:                    execution_command.ExecutionCommand{Entrypoint: new("/bin/worker"), Arguments: []string{"consume", "--fast"}},
			PollingIntervalSeconds:     new(int32(10)),
			MaxReplicaCount:            8,
			MinReplicaCount:            new(int32(2)),
			SuccessfulJobsHistoryLimit: new(int32(0)),
			FailedJobsHistoryLimit:     new(int32(5)),
			ScalingStrategy:            new(qovery.KEDAJOBSCALINGSTRATEGY_EAGER),
			MultipleScalersCalculation: new(qovery.KEDAMULTIPLESCALERSCALCULATION_AVG),
			Scalers:                    []autoscaling.Scaler{testKedaScaler("a", "generated-a")},
		}

		back := JobScheduleKedaFromDomainJobScheduleKeda(domain, nil).toUpsertRequest()

		assert.Equal(t, domain, back)
	})

	t.Run("prior_supplies_scaler_order_and_trigger_auth_names", func(t *testing.T) {
		t.Parallel()

		// The API returns the scalers in creation order and generates the trigger
		// authentication names: the state keeps the configured order and names.
		prior := JobScheduleKedaFromDomainJobScheduleKeda(job.JobScheduleKeda{
			MaxReplicaCount: 1,
			Scalers:         []autoscaling.Scaler{testKedaScaler("b", "configured-b"), testKedaScaler("a", "configured-a")},
		}, nil)

		actual := JobScheduleKedaFromDomainJobScheduleKeda(job.JobScheduleKeda{
			MaxReplicaCount: 1,
			Scalers:         []autoscaling.Scaler{testKedaScaler("a", "generated-a"), testKedaScaler("b", "generated-b")},
		}, &prior)

		scalers := scalersFromList(actual.Scalers)
		require.Len(t, scalers, 2)
		assert.Equal(t, "b", scalers[0].ID)
		assert.Equal(t, "configured-b", scalers[0].TriggerAuth.Name)
		assert.Equal(t, "a", scalers[1].ID)
		assert.Equal(t, "configured-a", scalers[1].TriggerAuth.Name)
	})

	t.Run("prior_keeps_empty_arguments", func(t *testing.T) {
		t.Parallel()

		prior := &JobScheduleKeda{Command: ExecutionCommand{Entrypoint: types.StringNull(), Arguments: []types.String{}}, Scalers: types.ListNull(types.ObjectType{AttrTypes: autoscalingScalerAttrTypes()})}
		model := JobScheduleKedaFromDomainJobScheduleKeda(job.JobScheduleKeda{MaxReplicaCount: 1}, prior)

		assert.Equal(t, []types.String{}, model.Command.Arguments)
	})
}

func TestJobScheduleFromDomainJobSchedule_Keda(t *testing.T) {
	t.Parallel()

	schedule := JobScheduleFromDomainJobSchedule(job.JobSchedule{
		Keda: &job.JobScheduleKeda{MaxReplicaCount: 2, Scalers: []autoscaling.Scaler{testKedaScaler("a", "generated-a")}},
	}, nil)

	require.NotNil(t, schedule.Keda)
	assert.Nil(t, schedule.CronJob)
	assert.Nil(t, schedule.OnStart)
	assert.True(t, schedule.LifecycleType.IsNull())
	assert.Equal(t, types.Int64Value(2), schedule.Keda.MaxReplicaCount)

	request := schedule.toUpsertRequest()
	require.NotNil(t, request.Keda)
	assert.Nil(t, request.CronJob)
	assert.Nil(t, request.LifecycleType)
}

var testJobKedaPlanAttrTypes = map[string]attr.Type{
	"min_replica_count": types.Int64Type,
	"max_replica_count": types.Int64Type,
}

func testJobKedaPlan(t *testing.T, keda types.Object) tfsdk.Plan {
	t.Helper()

	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"schedule": schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{
			"keda": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
				"min_replica_count": schema.Int64Attribute{Optional: true},
				"max_replica_count": schema.Int64Attribute{Required: true},
			}},
		}},
	}}
	return newTestPlan(t, s, map[string]attr.Value{
		"schedule": types.ObjectValueMust(
			map[string]attr.Type{"keda": types.ObjectType{AttrTypes: testJobKedaPlanAttrTypes}},
			map[string]attr.Value{"keda": keda},
		),
	})
}

func TestValidateJobKedaPlan(t *testing.T) {
	t.Parallel()

	keda := func(minReplicas, maxReplicas types.Int64) types.Object {
		return types.ObjectValueMust(testJobKedaPlanAttrTypes, map[string]attr.Value{
			"min_replica_count": minReplicas,
			"max_replica_count": maxReplicas,
		})
	}

	testCases := []struct {
		TestName  string
		Keda      types.Object
		ExpectErr bool
	}{
		{TestName: "no_keda", Keda: types.ObjectNull(testJobKedaPlanAttrTypes)},
		{TestName: "no_min", Keda: keda(types.Int64Null(), types.Int64Value(3))},
		{TestName: "min_equal_to_max", Keda: keda(types.Int64Value(3), types.Int64Value(3))},
		{TestName: "unknown_max", Keda: keda(types.Int64Value(3), types.Int64Unknown())},
		{TestName: "min_above_max", Keda: keda(types.Int64Value(4), types.Int64Value(3)), ExpectErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			t.Parallel()

			var diags diag.Diagnostics
			validateJobKedaPlan(context.Background(), testJobKedaPlan(t, tc.Keda), &diags)
			assert.Equal(t, tc.ExpectErr, diags.HasError(), "%v", diags)
		})
	}
}
