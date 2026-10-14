package constant

type TaskPlatform string

const (
	TaskPlatformSuno       TaskPlatform = "suno"
	TaskPlatformMidjourney              = "mj"
	TaskPlatformMiniMaxV2               = "minimax-video-v2"
)

const (
	SunoActionMusic  = "MUSIC"
	SunoActionLyrics = "LYRICS"

	TaskActionImageToVideo     = "image_to_video"
	TaskActionTextToVideo      = "text_to_video"
	TaskActionFirstTailToVideo = "first_tail_to_video"
	TaskActionReferenceToVideo = "reference_to_video"
	TaskActionRemix            = "remix"
	TaskActionSecondSampling   = "secondSampling"
	TaskActionContinuation     = "continuation"

	// TaskActionMaterialUpload is the retired H3 asset-upload action. Nothing
	// writes it any more: reference media is a public URL the vendor fetches, so
	// uploads no longer become task rows. The constant stays because existing
	// deployments still hold those historical rows.
	TaskActionMaterialUpload = "material_upload"

	// Legacy action names still written by the local Go task adaptors.
	// Persisted rows are mapped to the canonical vocabulary by
	// NormalizeTaskAction.
	TaskActionGenerate          = "generate"
	TaskActionTextGenerate      = "textGenerate"
	TaskActionFirstTailGenerate = "firstTailGenerate"
	TaskActionReferenceGenerate = "referenceGenerate"
)

var legacyTaskActionAliases = map[string]string{
	"generate":          TaskActionImageToVideo,
	"textGenerate":      TaskActionTextToVideo,
	"firstTailGenerate": TaskActionFirstTailToVideo,
	"referenceGenerate": TaskActionReferenceToVideo,
	"remixGenerate":     TaskActionRemix,
}

// TaskLogHiddenActions lists internal bookkeeping actions that never belonged
// in the task log. Their rows are lookup handles, not user-facing tasks, so
// listings and their counts must not return them.
var TaskLogHiddenActions = []string{TaskActionMaterialUpload}

// TaskPluginEnabled is the master switch for the whole task-plugin system.
// When disabled, factory and override plugins both stop serving.
var TaskPluginEnabled = true

// NormalizeTaskAction maps persisted legacy action names to the canonical task
// action vocabulary. Unknown platform-specific actions pass through unchanged.
func NormalizeTaskAction(action string) string {
	if canonical, ok := legacyTaskActionAliases[action]; ok {
		return canonical
	}
	return action
}

var SunoModel2Action = map[string]string{
	"suno_music":  SunoActionMusic,
	"suno_lyrics": SunoActionLyrics,
}
