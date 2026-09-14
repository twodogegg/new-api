package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetByTaskIdReturnsNilOnlyWhenTaskDoesNotExist(t *testing.T) {
	task := &Task{TaskID: "lookup-test-task", UserId: 77, Status: TaskStatusQueued}
	require.NoError(t, DB.Create(task).Error)

	found, exists, err := GetByTaskId(77, "lookup-test-task")
	require.NoError(t, err)
	require.True(t, exists)
	require.NotNil(t, found)
	require.Equal(t, task.ID, found.ID)

	missing, exists, err := GetByTaskId(77, "missing-task")
	require.NoError(t, err)
	require.False(t, exists)
	require.Nil(t, missing)
}
