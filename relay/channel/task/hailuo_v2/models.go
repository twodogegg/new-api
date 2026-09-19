package hailuov2

type CreateResponse struct {
	TaskID string `json:"task_id"`
}

type QueryResponse struct {
	Task VideoTask `json:"task"`
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Type     string `json:"type"`
	Message  string `json:"message"`
	HTTPCode string `json:"http_code"`
}

type VideoTask struct {
	ID       string             `json:"id"`
	Status   string             `json:"status"`
	Progress *VideoTaskProgress `json:"progress,omitempty"`
	Content  VideoTaskContent   `json:"content,omitempty"`
	Error    *VideoTaskError    `json:"error,omitempty"`
	Usage    VideoTaskUsage     `json:"usage,omitempty"`
}

type VideoTaskProgress struct {
	Stage   string `json:"stage,omitempty"`
	Percent *int   `json:"percent,omitempty"`
}

type VideoTaskContent struct {
	URL string `json:"url,omitempty"`
}

type VideoTaskError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

type VideoTaskUsage struct {
	TotalSeconds    int `json:"total_seconds,omitempty"`
	InputSeconds    int `json:"input_seconds,omitempty"`
	OutputSeconds   int `json:"output_seconds,omitempty"`
	InputImageCount int `json:"input_image_count,omitempty"`
}
