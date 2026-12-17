// Package artwork talks to OpenRouter's dedicated Images API. It only
// accepts inline raster output, so no provider-supplied URL is fetched.
package artwork

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Model struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Ratios []string `json:"-"`
}

type Client struct {
	URL  string
	HTTP *http.Client
}

type capability struct {
	Min    int
	Values []string
}

// Models excludes edit-only tools that require an input image.
func (c Client) Models(ctx context.Context) ([]Model, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/images/models", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image catalog returned %d", res.StatusCode)
	}
	var body struct {
		Data []struct {
			ID, Name     string
			Architecture struct {
				Inputs  []string `json:"input_modalities"`
				Outputs []string `json:"output_modalities"`
			}
			Parameters struct {
				References capability `json:"input_references"`
				Aspect     capability `json:"aspect_ratio"`
				Format     capability `json:"output_format"`
			} `json:"supported_parameters"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&body); err != nil {
		return nil, err
	}
	var models []Model
	for _, m := range body.Data {
		formats := m.Parameters.Format.Values
		if !slices.Contains(m.Architecture.Inputs, "text") || !slices.Contains(m.Architecture.Outputs, "image") || m.Parameters.References.Min > 0 ||
			(len(formats) > 0 && !slices.ContainsFunc(formats, func(s string) bool { return s == "png" || s == "webp" || s == "jpeg" || s == "jpg" })) {
			continue
		}
		models = append(models, Model{ID: m.ID, Name: m.Name, Ratios: m.Parameters.Aspect.Values})
	}
	return models, nil
}

type StatusError int

func (e StatusError) Error() string { return fmt.Sprintf("image request returned %d", int(e)) }

func (c Client) Generate(ctx context.Context, key string, model Model, prompt, ratio string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	input := map[string]any{"model": model.ID, "prompt": prompt, "response_format": "b64_json", "n": 1}
	if slices.Contains(model.Ratios, ratio) {
		input["aspect_ratio"] = ratio
	}
	body, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/images", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-OpenRouter-Title", "ide8flow")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", StatusError(res.StatusCode)
	}
	var reply struct {
		Data []struct {
			B64 string `json:"b64_json"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&reply); err != nil || len(reply.Data) == 0 || strings.TrimSpace(reply.Data[0].B64) == "" {
		return "", errors.New("no inline image")
	}
	return raster(ctx, reply.Data[0].B64)
}
