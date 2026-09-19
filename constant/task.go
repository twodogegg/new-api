package constant

type TaskPlatform string

const (
	TaskPlatformSuno       TaskPlatform = "suno"
	TaskPlatformMidjourney              = "mj"
	TaskPlatformMiniMaxV2               = "minimax-video-v2"
)

const MiniMaxH3ModelName = "MiniMax-H3"

// MiniMaxH3GoldfishModelName is an alias for an H3 extension deployment
// that shares the same public request format as MiniMax-H3.
const MiniMaxH3GoldfishModelName = "h3-goldfish"

// MiniMaxH3SingularityModelName is an alias for the Singularity H3 deployment.
const MiniMaxH3SingularityModelName = "h3-singularity"

func IsMiniMaxH3Model(modelName string) bool {
	return modelName == MiniMaxH3ModelName ||
		modelName == MiniMaxH3GoldfishModelName ||
		modelName == MiniMaxH3SingularityModelName
}

const (
	SunoActionMusic  = "MUSIC"
	SunoActionLyrics = "LYRICS"

	TaskActionGenerate          = "generate"
	TaskActionTextGenerate      = "textGenerate"
	TaskActionFirstTailGenerate = "firstTailGenerate"
	TaskActionReferenceGenerate = "referenceGenerate"
	TaskActionRemix             = "remixGenerate"
	TaskActionSecondSampling    = "secondSampling"
	TaskActionContinuation      = "continuation"
)

var SunoModel2Action = map[string]string{
	"suno_music":  SunoActionMusic,
	"suno_lyrics": SunoActionLyrics,
}
