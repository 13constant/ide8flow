package backend

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Only text blocks belong in editable pages. Ignore tool calls, thinking
// blocks, signatures and any provider metadata in regular and streamed replies.
type claudeBlock struct {
	Type string
	Text string
	Stop string `json:"stop_reason"`
}

func claudeStop(reason string) error {
	switch reason {
	case "max_tokens", "model_context_window_exceeded":
		return errIncompleteDesign
	case "", "end_turn", "stop_sequence":
		return nil
	default:
		return errors.New("Claude did not complete a text response")
	}
}

func readClaudeMessage(body io.Reader) (string, error) {
	var reply struct {
		Type    string
		Content []claudeBlock
		Stop    string `json:"stop_reason"`
	}
	if err := json.NewDecoder(body).Decode(&reply); err != nil {
		return "", err
	}
	if reply.Type == "error" {
		return "", errors.New("Claude returned an error")
	}
	var text strings.Builder
	for _, b := range reply.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	if err := claudeStop(reply.Stop); err != nil {
		if errors.Is(err, errIncompleteDesign) {
			return text.String(), err
		}
		return "", err
	}
	if text.Len() == 0 {
		return "", errIncompleteDesign
	}
	return text.String(), nil
}
