package backend

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const generationMediaType = "application/x-ndjson"

type generationEvent struct {
	Skills []skillSummary `json:"skills,omitempty"`
	Type   string         `json:"type"`
	Step   string         `json:"step,omitempty"`
	Title  string         `json:"title,omitempty"`
	Detail string         `json:"detail,omitempty"`
	Result any            `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
}

type generationResponse struct {
	writer  http.ResponseWriter
	flusher http.Flusher
}

func startGeneration(w http.ResponseWriter, r *http.Request, g *generator, detail string) generationResponse {
	// A flow can span many provider calls. The request context still cancels them on disconnect.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	response := generationResponse{writer: w}
	if !strings.Contains(r.Header.Get("Accept"), generationMediaType) {
		return response
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		return response
	}
	response.flusher = flusher
	w.Header().Set("Content-Type", generationMediaType+"; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	g.progress = func(step, title, detail string, names ...string) {
		response.emit(generationEvent{Type: "progress", Step: step, Title: title, Detail: detail, Skills: describeSkills(names)})
	}
	g.report("brief", "Design brief received", detail)
	return response
}

func (s generationResponse) emit(event generationEvent) {
	if err := json.NewEncoder(s.writer).Encode(event); err == nil {
		s.flusher.Flush()
	}
}

func (s generationResponse) result(payload any) {
	if s.flusher == nil {
		jsonResponse(s.writer, http.StatusOK, payload)
		return
	}
	s.emit(generationEvent{Type: "result", Result: payload})
}

func (s generationResponse) fail(err apiError) {
	if s.flusher == nil {
		fail(s.writer, err)
		return
	}
	s.emit(generationEvent{Type: "error", Error: err.message})
}

func (g generator) report(step, title, detail string, names ...string) {
	if g.progress != nil {
		g.progress(step, title, detail, names...)
	}
}

func (g generator) readOpenRouterStream(body io.Reader) (string, error) {
	reader := bufio.NewReader(body)
	var event, output strings.Builder
	var lastReport time.Time
	var stopped bool

	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			if output.Len() != 0 {
				return output.String(), errIncompleteDesign
			}
			return "", err
		}
		if err == io.EOF && line == "" && event.Len() == 0 {
			if stopped {
				return output.String(), nil
			}
			return output.String(), errIncompleteDesign
		}
		line = strings.TrimRight(line, "\r\n")
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			if event.Len() > 0 {
				event.WriteByte('\n')
			}
			event.WriteString(strings.TrimPrefix(data, " "))
			continue
		}
		if line != "" || event.Len() == 0 {
			continue
		}
		data := event.String()
		event.Reset()
		if strings.TrimSpace(data) == "[DONE]" {
			return output.String(), nil
		}
		var chunk struct {
			Error   *struct{} `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if decodeErr := json.Unmarshal([]byte(data), &chunk); decodeErr != nil {
			if err == io.EOF && output.Len() > 0 {
				return output.String(), errIncompleteDesign
			}
			return "", decodeErr
		}
		if chunk.Error != nil {
			return "", errors.New("the model ended its response with an error")
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		output.WriteString(choice.Delta.Content)
		switch choice.FinishReason {
		case "length":
			return output.String(), errIncompleteDesign
		case "stop":
			stopped = true
		case "error", "content_filter":
			return "", errors.New("the model ended its response with an error")
		}
		if choice.Delta.Content == "" {
			continue
		}
		if lastReport.IsZero() {
			g.report("drafting", "Writing the design", "The first part of the design arrived from OpenRouter.")
			lastReport = time.Now()
		} else if time.Since(lastReport) >= time.Second {
			g.report("drafting", "Writing the design", fmt.Sprintf("%.1f KB of design output received.", float64(output.Len())/1024))
			lastReport = time.Now()
		}
	}
}
