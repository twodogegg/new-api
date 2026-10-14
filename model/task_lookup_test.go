package model

import (
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/constant"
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

func TestTaskGetAllTokenTaskScopesByTokenAndSupportsLegacyRows(t *testing.T) {
	const userID = 701
	const tokenID = 1701

	tasks := []*Task{
		{TaskID: "token-task-new", UserId: userID, TokenId: tokenID, Status: TaskStatusSuccess},
		{TaskID: "token-task-legacy", UserId: userID, PrivateData: TaskPrivateData{TokenId: tokenID}, Status: TaskStatusFailure},
		{TaskID: "other-token-task", UserId: userID, TokenId: tokenID + 1, Status: TaskStatusSuccess},
		{TaskID: "other-user-task", UserId: userID + 1, TokenId: tokenID, Status: TaskStatusSuccess},
		{TaskID: "other-user-legacy-task", UserId: userID + 1, PrivateData: TaskPrivateData{TokenId: tokenID}, Status: TaskStatusSuccess},
	}
	for _, task := range tasks {
		require.NoError(t, DB.Create(task).Error)
	}

	query := SyncTaskQueryParams{}
	items := TaskGetAllTokenTask(userID, tokenID, 0, 20, query)
	require.Len(t, items, 2)
	require.Equal(t, int64(2), TaskCountAllTokenTask(userID, tokenID, query))
	ids := map[string]bool{}
	for _, item := range items {
		ids[item.TaskID] = true
	}
	require.True(t, ids["token-task-new"])
	require.True(t, ids["token-task-legacy"])

	page := TaskGetAllTokenTask(userID, tokenID, 1, 1, query)
	require.Len(t, page, 1)
	require.NotEqual(t, "other-token-task", page[0].TaskID)

	succeeded := query
	succeeded.Status = "succeeded"
	require.Len(t, TaskGetAllTokenTask(userID, tokenID, 0, 20, succeeded), 1)
}

func TestTaskListFiltersMatchModelAndGenerationDuration(t *testing.T) {
	const userID = 702
	tasks := []*Task{
		{TaskID: "task-filter-match", UserId: userID, ModelName: "MiniMax-H3", Duration: 11},
		{TaskID: "task-filter-model", UserId: userID, ModelName: "MiniMax-H3", Duration: 5},
		{TaskID: "task-filter-duration", UserId: userID, ModelName: "other-model", Duration: 11},
	}
	for _, task := range tasks {
		require.NoError(t, DB.Create(task).Error)
	}

	query := SyncTaskQueryParams{ModelName: "minimax", Duration: 11}
	items := TaskGetAllUserTask(userID, 0, 20, query)
	require.Len(t, items, 1)
	require.Equal(t, "task-filter-match", items[0].TaskID)
	require.Equal(t, int64(1), TaskCountAllUserTask(userID, query))
}

// Material uploads are reference handles for a later video task, not tasks a
// user runs. They must stay resolvable by ID but never appear in the task log.
func TestTaskListsHideMaterialUploadHandles(t *testing.T) {
	const userID = 703
	const tokenID = 1703

	tasks := []*Task{
		{TaskID: "log-video-task", UserId: userID, TokenId: tokenID, Action: constant.TaskActionReferenceToVideo, Status: TaskStatusSuccess},
		{TaskID: "log-upload-handle", UserId: userID, TokenId: tokenID, Action: constant.TaskActionMaterialUpload, Status: TaskStatusSuccess},
	}
	for _, task := range tasks {
		require.NoError(t, DB.Create(task).Error)
	}

	userItems := TaskGetAllUserTask(userID, 0, 20, SyncTaskQueryParams{})
	require.Len(t, userItems, 1)
	require.Equal(t, "log-video-task", userItems[0].TaskID)
	require.Equal(t, int64(1), TaskCountAllUserTask(userID, SyncTaskQueryParams{}))

	scope := SyncTaskQueryParams{UserID: strconv.Itoa(userID)}
	adminItems := TaskGetAllTasks(0, 20, scope)
	require.Len(t, adminItems, 1)
	require.Equal(t, "log-video-task", adminItems[0].TaskID)
	require.Equal(t, int64(1), TaskCountAllTasks(scope))

	tokenItems := TaskGetAllTokenTask(userID, tokenID, 0, 20, SyncTaskQueryParams{})
	require.Len(t, tokenItems, 1)
	require.Equal(t, "log-video-task", tokenItems[0].TaskID)
	require.Equal(t, int64(1), TaskCountAllTokenTask(userID, tokenID, SyncTaskQueryParams{}))

	// Neither an explicit action filter nor a status filter may leak the handle.
	require.Empty(t, TaskGetAllUserTask(userID, 0, 20, SyncTaskQueryParams{Action: constant.TaskActionMaterialUpload}))
	succeeded := SyncTaskQueryParams{Status: string(TaskStatusSuccess)}
	require.Len(t, TaskGetAllUserTask(userID, 0, 20, succeeded), 1)
	require.Equal(t, int64(1), TaskCountAllUserTask(userID, succeeded))

	// The handle stays addressable for upload resolution and video submission.
	found, exists, err := GetByTaskId(userID, "log-upload-handle")
	require.NoError(t, err)
	require.True(t, exists)
	require.NotNil(t, found)
}
