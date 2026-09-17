package common

import (
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Base64ImagePayloadMinLen keeps ordinary IDs, prompts, and short encoded
// values intact while omitting media-sized payloads from diagnostic records.
const Base64ImagePayloadMinLen = 1024

// RedactBase64ImagePayloads replaces large base64 payloads in a JSON document
// with a short placeholder. Callers retain the original bytes separately when
// they need to serve the image itself.
func RedactBase64ImagePayloads(payload string) string {
	if payload == "" {
		return payload
	}
	type replacement struct {
		path  string
		value string
	}
	var replacements []replacement
	var walk func(node gjson.Result, path string)
	walk = func(node gjson.Result, path string) {
		switch node.Type {
		case gjson.JSON:
			node.ForEach(func(key, value gjson.Result) bool {
				childPath := escapeJSONPathSegment(key.String())
				if path != "" {
					childPath = path + "." + childPath
				}
				walk(value, childPath)
				return true
			})
		case gjson.String:
			if value := node.String(); IsBase64ImagePayload(value) {
				replacements = append(replacements, replacement{
					path:  path,
					value: fmt.Sprintf("[base64 image data omitted, %d chars]", len(value)),
				})
			}
		}
	}
	walk(gjson.Parse(payload), "")
	for _, item := range replacements {
		updated, err := sjson.Set(payload, item.path, item.value)
		if err != nil {
			return payload
		}
		payload = updated
	}
	return payload
}

// IsBase64ImagePayload identifies the data URLs and raw base64 image payloads
// accepted by image APIs. The size threshold avoids replacing normal fields.
func IsBase64ImagePayload(value string) bool {
	if len(value) < Base64ImagePayloadMinLen {
		return false
	}
	if len(value) >= len("data:") && strings.EqualFold(value[:len("data:")], "data:") {
		separator := strings.IndexByte(value, ',')
		if separator < len(";base64") || !strings.EqualFold(value[separator-len(";base64"):separator], ";base64") {
			return false
		}
		value = value[separator+1:]
	}
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9':
		case c == '+', c == '/', c == '=', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func escapeJSONPathSegment(segment string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`, `.`, `\.`, `|`, `\|`, `#`, `\#`, `@`, `\@`, `*`, `\*`,
		`?`, `\?`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`, `(`, `\(`, `)`, `\)`,
	)
	return replacer.Replace(segment)
}
