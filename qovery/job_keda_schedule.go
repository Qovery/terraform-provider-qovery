package qovery

import (
	"context"
	"fmt"
	"math"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/autoscaling"
	"github.com/qovery/terraform-provider-qovery/internal/domain/execution_command"
	"github.com/qovery/terraform-provider-qovery/internal/domain/job"
	"github.com/qovery/terraform-provider-qovery/qovery/descriptions"
	"github.com/qovery/terraform-provider-qovery/qovery/validators"
)

// Descriptions of qovery_job.schedule.keda, shared by the resource and data source schemas.
const (
	jobKedaDescription = "KEDA settings: KEDA polls `scalers` and starts one job per pending event, up to `max_replica_count` at the same time. " +
		"It requires KEDA on the cluster."
	jobKedaCommandDescription         = "Command the KEDA job runs."
	jobKedaPollingIntervalDescription = "Seconds between two polls of the scalers (KEDA `pollingInterval`)."
	jobKedaMaxReplicaCountDescription = "Maximum number of jobs running at the same time (KEDA `maxReplicaCount`)."
	jobKedaMinReplicaCountDescription = "Jobs kept running even without pending events (KEDA `minReplicaCount`): the job must then wait for work instead of exiting, or KEDA restarts it at every poll. " +
		"It must not exceed `max_replica_count`. Unset leaves KEDA's default of 0."
	jobKedaSuccessfulJobsHistoryLimitDescription = "Finished successful jobs kept (KEDA `successfulJobsHistoryLimit`). Unset keeps 1."
	jobKedaFailedJobsHistoryLimitDescription     = "Failed jobs kept (KEDA `failedJobsHistoryLimit`). Unset keeps 1."
	jobKedaScalingStrategyDescription            = "How pending events and running jobs give the number of jobs to start at each poll (KEDA `scalingStrategy.strategy`): " +
		"`DEFAULT` starts the pending events minus the running jobs, `ACCURATE` suits scalers whose count excludes the events running jobs already took (e.g. locked queue messages), " +
		"and `EAGER` fills every free slot up to `max_replica_count`. Unset leaves KEDA's default, `DEFAULT`."
	jobKedaMultipleScalersCalculationDescription = "How the pending events of several scalers combine (KEDA `scalingStrategy.multipleScalersCalculation`). Unset leaves KEDA's default, `MAX`."
	jobKedaScalersDescription                    = "KEDA scalers whose pending events start the jobs."
)

// jobKedaResourceSchema returns the resource schema attribute of qovery_job.schedule.keda.
func jobKedaResourceSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: jobKedaDescription,
		Optional:            true,
		Validators: []validator.Object{
			objectvalidator.ConflictsWith(
				path.MatchRelative().AtParent().AtName("cronjob"),
				path.MatchRelative().AtParent().AtName("on_start"),
				path.MatchRelative().AtParent().AtName("on_stop"),
				path.MatchRelative().AtParent().AtName("on_delete"),
				path.MatchRelative().AtParent().AtName("lifecycle_type"),
			),
		},
		Attributes: map[string]schema.Attribute{
			"command": schema.SingleNestedAttribute{
				MarkdownDescription: jobKedaCommandDescription,
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"entrypoint": schema.StringAttribute{
						MarkdownDescription: entrypointDescription,
						Optional:            true,
					},
					"arguments": schema.ListAttribute{
						MarkdownDescription: argumentsDescription + omittedSetsNoneNote,
						Optional:            true,
						ElementType:         types.StringType,
						Computed:            true,
						Default:             listdefault.StaticValue(types.ListNull(types.StringType)),
					},
				},
			},
			"polling_interval_seconds": schema.Int64Attribute{
				MarkdownDescription: descriptions.NewInt64MinMaxDescription(
					jobKedaPollingIntervalDescription,
					job.MinJobScheduleKedaPollingIntervalSeconds,
					job.MaxJobScheduleKedaPollingIntervalSeconds,
					new(int64(job.DefaultJobScheduleKedaPollingIntervalSeconds)),
				),
				Optional: true,
				Computed: true,
				Default:  int64default.StaticInt64(job.DefaultJobScheduleKedaPollingIntervalSeconds),
				Validators: []validator.Int64{
					int64validator.Between(job.MinJobScheduleKedaPollingIntervalSeconds, job.MaxJobScheduleKedaPollingIntervalSeconds),
				},
			},
			"max_replica_count": schema.Int64Attribute{
				MarkdownDescription: descriptions.NewInt64MinDescription(jobKedaMaxReplicaCountDescription, job.MinJobScheduleKedaMaxReplicaCount, nil),
				Required:            true,
				Validators: []validator.Int64{
					// The API takes an int32: a larger value would wrap when converted
					int64validator.Between(job.MinJobScheduleKedaMaxReplicaCount, math.MaxInt32),
				},
			},
			"min_replica_count": schema.Int64Attribute{
				MarkdownDescription: descriptions.NewInt64MinDescription(jobKedaMinReplicaCountDescription, 0, nil),
				Optional:            true,
				Validators: []validator.Int64{
					int64validator.Between(0, math.MaxInt32),
				},
			},
			"successful_jobs_history_limit": schema.Int64Attribute{
				MarkdownDescription: descriptions.NewInt64MinDescription(jobKedaSuccessfulJobsHistoryLimitDescription, 0, nil),
				Optional:            true,
				Validators: []validator.Int64{
					int64validator.Between(0, math.MaxInt32),
				},
			},
			"failed_jobs_history_limit": schema.Int64Attribute{
				MarkdownDescription: descriptions.NewInt64MinDescription(jobKedaFailedJobsHistoryLimitDescription, 0, nil),
				Optional:            true,
				Validators: []validator.Int64{
					int64validator.Between(0, math.MaxInt32),
				},
			},
			"scaling_strategy": schema.StringAttribute{
				MarkdownDescription: descriptions.NewStringEnumDescription(
					jobKedaScalingStrategyDescription,
					clientEnumToStringArray(qovery.AllowedKedaJobScalingStrategyEnumValues),
					nil,
				),
				Optional: true,
				Validators: []validator.String{
					validators.NewStringEnumValidator(clientEnumToStringArray(qovery.AllowedKedaJobScalingStrategyEnumValues)),
				},
			},
			"multiple_scalers_calculation": schema.StringAttribute{
				MarkdownDescription: descriptions.NewStringEnumDescription(
					jobKedaMultipleScalersCalculationDescription,
					clientEnumToStringArray(qovery.AllowedKedaMultipleScalersCalculationEnumValues),
					nil,
				),
				Optional: true,
				Validators: []validator.String{
					validators.NewStringEnumValidator(clientEnumToStringArray(qovery.AllowedKedaMultipleScalersCalculationEnumValues)),
				},
			},
			"scalers": kedaScalersResourceSchema(jobKedaScalersDescription),
		},
	}
}

// jobKedaDataSourceSchema returns the data source schema attribute of qovery_job.schedule.keda,
// mirroring jobKedaResourceSchema: the data source shares the resource model.
func jobKedaDataSourceSchema() dsschema.SingleNestedAttribute {
	return dsschema.SingleNestedAttribute{
		MarkdownDescription: jobKedaDescription,
		Computed:            true,
		Attributes: map[string]dsschema.Attribute{
			"command": dsschema.SingleNestedAttribute{
				MarkdownDescription: jobKedaCommandDescription,
				Computed:            true,
				Attributes: map[string]dsschema.Attribute{
					"entrypoint": dsschema.StringAttribute{
						MarkdownDescription: entrypointDescription,
						Computed:            true,
					},
					"arguments": dsschema.ListAttribute{
						MarkdownDescription: argumentsDescription,
						Computed:            true,
						ElementType:         types.StringType,
					},
				},
			},
			"polling_interval_seconds": dsschema.Int64Attribute{
				MarkdownDescription: jobKedaPollingIntervalDescription,
				Computed:            true,
			},
			"max_replica_count": dsschema.Int64Attribute{
				MarkdownDescription: jobKedaMaxReplicaCountDescription,
				Computed:            true,
			},
			"min_replica_count": dsschema.Int64Attribute{
				MarkdownDescription: jobKedaMinReplicaCountDescription,
				Computed:            true,
			},
			"successful_jobs_history_limit": dsschema.Int64Attribute{
				MarkdownDescription: jobKedaSuccessfulJobsHistoryLimitDescription,
				Computed:            true,
			},
			"failed_jobs_history_limit": dsschema.Int64Attribute{
				MarkdownDescription: jobKedaFailedJobsHistoryLimitDescription,
				Computed:            true,
			},
			"scaling_strategy": dsschema.StringAttribute{
				MarkdownDescription: jobKedaScalingStrategyDescription,
				Computed:            true,
			},
			"multiple_scalers_calculation": dsschema.StringAttribute{
				MarkdownDescription: jobKedaMultipleScalersCalculationDescription,
				Computed:            true,
			},
			"scalers": kedaScalersDataSourceSchema(jobKedaScalersDescription),
		},
	}
}

// JobScheduleKeda is the Terraform model of qovery_job.schedule.keda.
type JobScheduleKeda struct {
	Command                    ExecutionCommand `tfsdk:"command"`
	PollingIntervalSeconds     types.Int64      `tfsdk:"polling_interval_seconds"`
	MaxReplicaCount            types.Int64      `tfsdk:"max_replica_count"`
	MinReplicaCount            types.Int64      `tfsdk:"min_replica_count"`
	SuccessfulJobsHistoryLimit types.Int64      `tfsdk:"successful_jobs_history_limit"`
	FailedJobsHistoryLimit     types.Int64      `tfsdk:"failed_jobs_history_limit"`
	ScalingStrategy            types.String     `tfsdk:"scaling_strategy"`
	MultipleScalersCalculation types.String     `tfsdk:"multiple_scalers_calculation"`
	Scalers                    types.List       `tfsdk:"scalers"`
}

func (k JobScheduleKeda) toUpsertRequest() job.JobScheduleKeda {
	args := make([]string, len(k.Command.Arguments))
	for i, arg := range k.Command.Arguments {
		args[i] = ToString(arg)
	}

	var scalingStrategy *qovery.KedaJobScalingStrategy
	if v := ToStringPointer(k.ScalingStrategy); v != nil {
		scalingStrategy = new(qovery.KedaJobScalingStrategy(*v))
	}

	var multipleScalersCalculation *qovery.KedaMultipleScalersCalculation
	if v := ToStringPointer(k.MultipleScalersCalculation); v != nil {
		multipleScalersCalculation = new(qovery.KedaMultipleScalersCalculation(*v))
	}

	return job.JobScheduleKeda{
		Command: execution_command.ExecutionCommand{
			Entrypoint: ToStringPointer(k.Command.Entrypoint),
			Arguments:  args,
		},
		PollingIntervalSeconds:     ToInt32Pointer(k.PollingIntervalSeconds),
		MaxReplicaCount:            ToInt32(k.MaxReplicaCount),
		MinReplicaCount:            ToInt32Pointer(k.MinReplicaCount),
		SuccessfulJobsHistoryLimit: ToInt32Pointer(k.SuccessfulJobsHistoryLimit),
		FailedJobsHistoryLimit:     ToInt32Pointer(k.FailedJobsHistoryLimit),
		ScalingStrategy:            scalingStrategy,
		MultipleScalersCalculation: multipleScalersCalculation,
		Scalers:                    scalersFromList(k.Scalers),
	}
}

// JobScheduleKedaFromDomainJobScheduleKeda converts the domain KEDA schedule into its Terraform
// model. prior is the value it replaces (the plan on Create and Update, the state on Read, nil on
// import and in the data source): it keeps the null-or-empty shape of the command and supplies
// the order and trigger authentication names of the scalers, see scalersToList.
func JobScheduleKedaFromDomainJobScheduleKeda(k job.JobScheduleKeda, prior *JobScheduleKeda) JobScheduleKeda {
	priorEntrypoint := types.StringNull()
	var priorArgs []types.String
	var priorScalers []autoscaling.Scaler
	if prior != nil {
		priorEntrypoint = prior.Command.Entrypoint
		priorArgs = prior.Command.Arguments
		priorScalers = scalersFromList(prior.Scalers)
	}

	scalingStrategy := types.StringNull()
	if k.ScalingStrategy != nil {
		scalingStrategy = types.StringValue(string(*k.ScalingStrategy))
	}

	multipleScalersCalculation := types.StringNull()
	if k.MultipleScalersCalculation != nil {
		multipleScalersCalculation = types.StringValue(string(*k.MultipleScalersCalculation))
	}

	return JobScheduleKeda{
		Command: ExecutionCommand{
			Entrypoint: optionalStringFromAPI(priorEntrypoint, k.Command.Entrypoint),
			Arguments:  argumentsFromDomain(k.Command.Arguments, priorArgs),
		},
		PollingIntervalSeconds:     FromInt32Pointer(k.PollingIntervalSeconds),
		MaxReplicaCount:            FromInt32(k.MaxReplicaCount),
		MinReplicaCount:            FromInt32Pointer(k.MinReplicaCount),
		SuccessfulJobsHistoryLimit: FromInt32Pointer(k.SuccessfulJobsHistoryLimit),
		FailedJobsHistoryLimit:     FromInt32Pointer(k.FailedJobsHistoryLimit),
		ScalingStrategy:            scalingStrategy,
		MultipleScalersCalculation: multipleScalersCalculation,
		Scalers:                    scalersToList(k.Scalers, priorScalers),
	}
}

// validateJobKedaPlan rejects at plan time a min_replica_count above max_replica_count, which the
// API would only refuse at apply.
func validateJobKedaPlan(ctx context.Context, plan tfsdk.Plan, diags *diag.Diagnostics) {
	if plan.Raw.IsNull() {
		return
	}

	kedaPath := path.Root("schedule").AtName("keda")
	var keda types.Object
	diags.Append(plan.GetAttribute(ctx, kedaPath, &keda)...)
	if diags.HasError() || keda.IsNull() || keda.IsUnknown() {
		return
	}

	minReplicas, okMin := keda.Attributes()["min_replica_count"].(types.Int64)
	maxReplicas, okMax := keda.Attributes()["max_replica_count"].(types.Int64)
	if !okMin || !okMax || minReplicas.IsNull() || minReplicas.IsUnknown() || maxReplicas.IsNull() || maxReplicas.IsUnknown() {
		return
	}

	if minReplicas.ValueInt64() > maxReplicas.ValueInt64() {
		diags.AddAttributeError(
			kedaPath.AtName("min_replica_count"),
			"Invalid KEDA Replica Count",
			fmt.Sprintf("schedule.keda.min_replica_count (%d) must not exceed schedule.keda.max_replica_count (%d).",
				minReplicas.ValueInt64(), maxReplicas.ValueInt64()),
		)
	}
}
