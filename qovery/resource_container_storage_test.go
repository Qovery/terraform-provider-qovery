//go:build unit && !integration
// +build unit,!integration

package qovery

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qovery/terraform-provider-qovery/client"
)

func TestContainerToUpsertRepositoryRequest_StorageID(t *testing.T) {
	t.Parallel()

	const stateStorageID = "0f6b1c2e-8a4d-4e5f-9b7a-3c2d1e0f9a8b"
	withStorages := func(storages ...Storage) Container {
		cont := nullPlanFor[Container](t, &containerResource{})
		cont.Healthchecks = &HealthChecks{}
		cont.Storages = StorageList(storages).toTerraformSet(context.Background())
		return cont
	}
	dataStorage := func(id types.String, size int64) Storage {
		return Storage{ID: id, Type: types.StringValue("FAST_SSD"), MountPoint: types.StringValue("/data"), Size: types.Int64Value(size)}
	}
	state := withStorages(dataStorage(types.StringValue(stateStorageID), 10))

	t.Run("size_change_keeps_the_state_id", func(t *testing.T) {
		t.Parallel()
		plan := withStorages(dataStorage(types.StringUnknown(), 20))

		request := plan.toUpsertRepositoryRequest(client.CustomDomainsDiff{}, &state)
		require.Len(t, request.Storages, 1)
		assert.Equal(t, new(stateStorageID), request.Storages[0].ID)
		assert.Equal(t, int32(20), request.Storages[0].Size)
	})

	t.Run("new_mount_point_sends_no_id", func(t *testing.T) {
		t.Parallel()
		moved := dataStorage(types.StringUnknown(), 10)
		moved.MountPoint = types.StringValue("/cache")
		plan := withStorages(moved)

		request := plan.toUpsertRepositoryRequest(client.CustomDomainsDiff{}, &state)
		require.Len(t, request.Storages, 1)
		assert.Nil(t, request.Storages[0].ID)
	})

	t.Run("create_sends_no_id", func(t *testing.T) {
		t.Parallel()
		plan := withStorages(dataStorage(types.StringUnknown(), 10))

		request := plan.toUpsertRepositoryRequest(client.CustomDomainsDiff{}, nil)
		require.Len(t, request.Storages, 1)
		assert.Nil(t, request.Storages[0].ID)
	})
}
