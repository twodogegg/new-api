package types

// TaskArtifact is the transport-neutral identity of one generated task output.
// relay/channel re-exports this type for adaptor compatibility.
type TaskArtifact struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	MimeType string `json:"mimeType,omitempty"`
}

type TaskArtifactClientRequest struct {
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers,omitempty"`
}

// TaskContentRequest describes the provider's existing artifact download.
// The relay and archival paths share it without depending on each other.
type TaskContentRequest struct {
	URL            string
	Method         string
	Headers        map[string]string
	Body           []byte
	Credentialless bool
	// ContentPath, when set, locates the artifact's bytes as a base64 string
	// in the JSON reply instead of the reply being the artifact; MimeType is
	// then its media type.
	ContentPath []any
	MimeType    string
}
