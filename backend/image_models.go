package backend

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"ide8flow/backend/internal/artwork"
)

// Only session settings authorize image requests. A brief, saved project or
// model completion cannot select the provider, model or request allowance.
type imageOptions struct {
	ImageModel string `json:"imageModel,omitempty"`
	ImageLimit int    `json:"imageLimit,omitempty"`
}

var imageListError = apiError{http.StatusBadGateway, "The OpenRouter image catalog is unavailable. Try again or turn image generation off."}

func (o *openRouter) artworkClient() artwork.Client {
	return artwork.Client{URL: o.endpoint, HTTP: o.client}
}

func (o *openRouter) imageModels(ctx context.Context) ([]artwork.Model, error) {
	o.mu.Lock()
	models, at := o.imageCatalog, o.imageCatalogAt
	o.mu.Unlock()
	if len(models) > 0 && time.Since(at) < 5*time.Minute {
		return models, nil
	}
	models, err := o.artworkClient().Models(ctx)
	if err != nil {
		return nil, imageListError
	}
	models = slices.DeleteFunc(models, func(m artwork.Model) bool { return len(m.ID) > 192 || !routerModelID.MatchString(m.ID) })
	if len(models) == 0 {
		return nil, imageListError
	}
	o.mu.Lock()
	o.imageCatalog, o.imageCatalogAt = models, time.Now()
	o.mu.Unlock()
	return models, nil
}

func (o *openRouter) imageModel(ctx context.Context, id string) (artwork.Model, error) {
	models, err := o.imageModels(ctx)
	if err != nil {
		return artwork.Model{}, err
	}
	for _, model := range models {
		if model.ID == id {
			return model, nil
		}
	}
	return artwork.Model{}, apiError{http.StatusBadRequest, "Choose an available text-to-image model or turn image generation off."}
}

func (o *openRouter) validateImages(ctx context.Context, opt *imageOptions) error {
	opt.ImageModel = strings.TrimSpace(opt.ImageModel)
	if opt.ImageModel == "" {
		opt.ImageLimit = 0
		return nil
	}
	if opt.ImageLimit == 0 {
		opt.ImageLimit = 1
	}
	if opt.ImageLimit < 1 || opt.ImageLimit > 8 {
		return apiError{http.StatusBadRequest, "Choose between 1 and 8 image requests per run."}
	}
	_, err := o.imageModel(ctx, opt.ImageModel)
	return err
}
