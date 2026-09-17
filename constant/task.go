package constant

type TaskPlatform string

const (
	TaskPlatformSuno       TaskPlatform = "suno"
	TaskPlatformMidjourney              = "mj"
	TaskPlatformMiniMaxV2               = "minimax-video-v2"
)

const MiniMaxH3ModelName = "MiniMax-H3"

// MiniMaxH3GoldfishModelName is a ref2va-only H3 extension deployment.
// It shares the MiniMax V2 video protocol but must carry reference media
// and cannot be used for text-only or first/last-frame generation.
const MiniMaxH3GoldfishModelName = "h3-goldfish"

// IsMiniMaxH3FamilyModel reports whether a model is served by the
// MiniMax H3 V2 video adaptor (base model or supported extension).
func IsMiniMaxH3FamilyModel(modelName string) bool {
	return modelName == MiniMaxH3ModelName || modelName == MiniMaxH3GoldfishModelName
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
)

var SunoModel2Action = map[string]string{
	"suno_music":  SunoActionMusic,
	"suno_lyrics": SunoActionLyrics,
}
