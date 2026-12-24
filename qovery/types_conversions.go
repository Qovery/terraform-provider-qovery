package qovery

import (
	"fmt"
	"time"

	"github.com/qovery/terraform-provider-qovery/internal/domain/helm"
	"github.com/qovery/terraform-provider-qovery/internal/domain/helmRepository"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/qovery/qovery-client-go"

	"github.com/qovery/terraform-provider-qovery/internal/domain/environment"
	"github.com/qovery/terraform-provider-qovery/internal/domain/gittoken"
	"github.com/qovery/terraform-provider-qovery/internal/domain/organization"
	"github.com/qovery/terraform-provider-qovery/internal/domain/port"
	"github.com/qovery/terraform-provider-qovery/internal/domain/registry"
	"github.com/qovery/terraform-provider-qovery/internal/domain/status"
	"github.com/qovery/terraform-provider-qovery/internal/domain/storage"
	"github.com/qovery/terraform-provider-qovery/internal/domain/terraformservice"
)

//
// Convert client enums to []string
//

type ClientEnum interface {
	environment.Mode |
		organization.Plan |
		port.Protocol |
		qovery.AllowedTrafficSourceKind |
		qovery.CloudProviderEnum |
		qovery.CloudVendorEnum |
		qovery.CustomDomainStatusEnum |
		qovery.DatabaseAccessibilityEnum |
		qovery.DatabaseModeEnum |
		qovery.DatabaseTypeEnum |
		qovery.EnvironmentNetworkIsolationPortProtocolEnum |
		qovery.EnvironmentNetworkIsolationReasonEnum |
		qovery.EnvironmentNetworkIsolationStateEnum |
		qovery.KubernetesEnum |
		qovery.PlanEnum |
		qovery.PortProtocolEnum |
		qovery.StateEnum |
		qovery.StorageTypeEnum |
		registry.Kind |
		status.State |
		storage.Type |
		qovery.BuildModeEnum |
		qovery.ClusterStateEnum |
		gittoken.GitTokenType |
		helmRepository.Kind |
		helm.Protocol |
		qovery.OrganizationAnnotationsGroupScopeEnum |
		qovery.JobLifecycleTypeEnum |
		qovery.KedaJobScalingStrategy |
		qovery.KedaMultipleScalersCalculation |
		terraformservice.TerraformAction
}

func clientEnumToStringArray[T ClientEnum](enum []T) []string {
	arr := make([]string, len(enum))
	for idx, e := range enum {
		arr[idx] = fmt.Sprintf("%s", e)
	}
	return arr
}

func fromClientEnum[T ClientEnum](v T) types.String {
	return FromString(string(v))
}

func fromClientEnumPointer[T ClientEnum](v *T) types.String {
	if v == nil {
		return basetypes.NewStringNull()
	}
	return fromClientEnum(*v)
}

//
// Convert to pointer
//

//go:fix inline
func StringAsPointer(v string) *string {
	return new(v)
}

func ToNullableString(v types.String) qovery.NullableString {
	if v.IsNull() || v.IsUnknown() {
		s := qovery.NewNullableString(nil)
		return *s
	}
	s := qovery.NewNullableString(v.ValueStringPointer())
	return *s
}

func ToString(v types.String) string {
	return v.ValueString()
}

func ToStringPointer(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueStringPointer()
}

func ToBool(v types.Bool) bool {
	return v.ValueBool()
}

func ToBoolPointer(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueBoolPointer()
}

func ToInt32(v types.Int64) int32 {
	return int32(v.ValueInt64())
}

func ToInt32Pointer(v types.Int64) *int32 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	i := int32(v.ValueInt64())
	return &i
}

func ToInt64Pointer(v types.Int64) *int32 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	i := int32(v.ValueInt64())
	return &i
}

func ToStringArray(v types.List) []string {
	if v.IsNull() || v.IsUnknown() {
		return []string{}
	}

	array := make([]string, 0, len(v.Elements()))
	for _, elem := range v.Elements() {
		array = append(array, ToString(elem.(types.String)))
	}

	return array
}

func ToStringArrayFromSet(v types.Set) []string {
	if v.IsNull() || v.IsUnknown() {
		return []string{}
	}

	array := make([]string, 0, len(v.Elements()))
	for _, elem := range v.Elements() {
		array = append(array, ToString(elem.(types.String)))
	}

	return array
}

func FromString(v string) types.String {
	return basetypes.NewStringValue(v)
}

func FromStringPointer(v *string) types.String {
	if v == nil {
		return basetypes.NewStringNull()
	}
	return FromString(*v)
}

func FromNullableString(v qovery.NullableString) types.String {
	if v.Get() == nil {
		return basetypes.NewStringNull()
	}
	return FromString(*v.Get())
}

func FromInt64(v int64) types.Int64 {
	return basetypes.NewInt64Value(v)
}

func FromUInt64(v uint64) types.Int64 {
	return basetypes.NewInt64Value(int64(v))
}

func FromInt32(v int32) types.Int64 {
	return FromInt64(int64(v))
}

func FromUInt32(v uint32) types.Int64 {
	return FromUInt64(uint64(v))
}

func FromInt32Pointer(v *int32) types.Int64 {
	if v == nil {
		return basetypes.NewInt64Null()
	}
	return FromInt32(*v)
}

func FromBool(v bool) types.Bool {
	return basetypes.NewBoolValue(v)
}

func FromBoolPointer(v *bool) types.Bool {
	if v == nil {
		return basetypes.NewBoolNull()
	}
	return FromBool(*v)
}

func FromStringArray(array []string) types.List {
	if array == nil {
		return basetypes.NewListNull(types.StringType)
	}

	elements := make([]attr.Value, 0, len(array))
	for _, v := range array {
		elements = append(elements, FromString(v))
	}
	value, _ := basetypes.NewListValue(types.StringType, elements)
	return value
}

// optionalStringFromAPI reads an Optional (not Computed) string attribute. The API value wins,
// so a change made outside Terraform shows up in the plan, except that nil or "" keeps a null
// prior (the plan on apply, the state on refresh): the API reports some unset values as "",
// which would otherwise fail the apply with "provider produced inconsistent result".
func optionalStringFromAPI(prior types.String, apiVal *string) types.String {
	if (apiVal == nil || *apiVal == "") && prior.IsNull() {
		return types.StringNull()
	}
	return FromStringPointer(apiVal)
}

// setFromAPIElements builds the state value of an Optional (not Computed) set attribute from
// what the API returns. The API elements always win, so a change made outside Terraform shows
// up in the plan. An empty API value takes the shape of prior (the plan on apply, the state on
// refresh): null stays null and [] stays [], because Terraform requires the value stored after
// apply to match the planned one.
func setFromAPIElements(elemType attr.Type, prior types.Set, elements []attr.Value) types.Set {
	if len(elements) == 0 && prior.IsNull() {
		return types.SetNull(elemType)
	}
	return types.SetValueMust(elemType, elements)
}

// emptyStringSet is the prior a data source passes to stringSetFromAPI. A data source has no
// plan to match, so it reports an empty API value as [].
func emptyStringSet() types.Set {
	return types.SetValueMust(types.StringType, []attr.Value{})
}

// stringSetFromAPI is setFromAPIElements for a set of strings, such as labels_group_ids.
func stringSetFromAPI(prior types.Set, values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.StringValue(v))
	}
	return setFromAPIElements(types.StringType, prior, elements)
}

// stringListFromAPI is the list version of stringSetFromAPI, for an Optional (not Computed)
// list of strings such as arguments: the API value always wins, and an empty one takes the
// shape of prior.
func stringListFromAPI(prior types.List, values []string) types.List {
	if len(values) == 0 && prior.IsNull() {
		return types.ListNull(types.StringType)
	}
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.StringValue(v))
	}
	return types.ListValueMust(types.StringType, elements)
}

// emptyStringList is the prior a data source passes to stringListFromAPI. A data source has no
// plan to match, so it reports an empty API value as [].
func emptyStringList() types.List {
	return types.ListValueMust(types.StringType, []attr.Value{})
}

// emptyStringMap is the prior a data source passes for a map of strings, such as the
// values_override maps of qovery_helm. A data source has no plan to match, so it reports an empty
// API value as {}.
func emptyStringMap() types.Map {
	return types.MapValueMust(types.StringType, map[string]attr.Value{})
}

func FromStringSet(array []string) types.Set {
	if array == nil {
		return basetypes.NewSetNull(types.StringType)
	}

	elements := make([]attr.Value, 0, len(array))
	for _, v := range array {
		elements = append(elements, FromString(v))
	}
	value, _ := basetypes.NewSetValue(types.StringType, elements)
	return value
}

func FromTime(t time.Time) types.String {
	return FromString(t.Format(time.RFC3339))
}

func FromTimePointer(t *time.Time) types.String {
	if t == nil {
		return basetypes.NewStringNull()
	}
	return FromTime(*t)
}
