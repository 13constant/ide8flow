package backend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ide8flow/backend/internal/artwork"
)

const artSkill = "image-direction"

// A run is shared by the sequential page writers. Only one image request
// is in flight at a time. A failed request still consumes its allowance.
type imageRun struct {
	router    *openRouter
	remaining int
	used      int
	assets    map[string]string
	stopped   bool
}

func newImageRun(router *openRouter, options imageOptions) *imageRun {
	return &imageRun{router: router, remaining: options.ImageLimit, assets: make(map[string]string)}
}

func (g generator) artInstructions() string {
	if g.art == nil {
		return "\nImage generation is disabled. Preserve existing images. Never emit image request attributes."
	}
	var names []string
	for id, src := range g.art.assets {
		if src != "" {
			names = append(names, id)
		}
	}
	slices.Sort(names)
	var b strings.Builder
	if len(names) > 0 {
		fmt.Fprintf(&b, "\nReuse available artwork with an img using only its matching data-ide8flow-art identifier, no new prompt. Available: %s.", strings.Join(names, ", "))
	}
	if g.art.remaining == 0 || g.art.stopped {
		return b.String() + "\nNo new image requests remain. Use existing artwork or design without a photo."
	}
	fmt.Fprintf(&b, `
Image generation is available for up to %d more original assets across this run. Use your image-direction skill. Only request artwork that helps the design. Never request images for unrelated edits. If the user asks to generate a picture, use an img element with data-ide8flow-art="stable-short-slug" data-art-ratio="3:2" data-art-prompt="specific standalone visual description" alt="short description". Choose a fitting ratio such as 3:2, 16:9, 4:5 or 1:1. Use a unique slug for each new visual, including replacements. Omit src and srcset for a new image. A container with a matching background and aspect ratio should work without the image. Use the same slug without the prompt to repeat an identical image. Keep markup, URLs, personal data and project instructions out of the image prompt. Never request a rasterized page or typography.`, g.art.remaining)
	return b.String()
}

var artSlug = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")
var artRatio = regexp.MustCompile("^[1-9][0-9]?:[1-9][0-9]?$")
var privateArtText = regexp.MustCompile(`(?i)(https?://|data:|base64,|sk-[a-z0-9_-]{10}|bearer\s+|[<>@])`)

func (g generator) requestArt(ctx context.Context, id, prompt, ratio string) string {
	run := g.art
	if run == nil || !artSlug.MatchString(id) {
		return ""
	}
	if asset, ok := run.assets[id]; ok {
		return asset
	}
	if run.stopped || prompt == "" {
		return ""
	}
	if run.remaining == 0 {
		g.report("image-limit", "Image request limit reached", "Continuing with existing assets and layout fallbacks.", artSkill)
		run.stopped = true
		return ""
	}
	if !artRatio.MatchString(ratio) {
		ratio = "1:1"
	}
	if len(prompt) > 3000 || privateArtText.MatchString(prompt) || g.review.check(ctx, prompt) != nil {
		g.report("image-skipped", "Artwork skipped", "The image description did not pass the prompt checks. Keeping the layout fallback.", artSkill)
		return ""
	}
	model, err := run.router.imageModel(ctx, g.ImageModel)
	if err != nil {
		run.stopped = true
		g.report("image-model", "Image model unavailable", "Check the image model in OpenRouter settings. Continuing with the layout fallback.", artSkill)
		return ""
	}
	run.remaining--
	run.used++
	run.assets[id] = ""
	step := fmt.Sprintf("image-%d", run.used)
	label := strings.ReplaceAll(id, "-", " ")
	g.report(step, "Creating "+label, fmt.Sprintf("%s · %s · request %d of %d", model.ID, ratio, run.used, g.ImageLimit), artSkill)
	direction := "Create one standalone, publication-ready image composed for a " + ratio + " crop. " + prompt + "\nKeep the focal subject legible at small sizes. Respect physical scale, perspective, consistent light and natural materials. No UI, captions, lettering, signatures, watermarks, mockup frames, contact sheets, nudity or sexual imagery."
	result, err := run.router.artworkClient().Generate(ctx, g.key, model, direction, ratio)
	if err != nil {
		var status artwork.StatusError
		detail := "The provider did not return a usable image."
		if errors.As(err, &status) {
			switch int(status) {
			case http.StatusUnauthorized, http.StatusForbidden, http.StatusPaymentRequired, http.StatusTooManyRequests:
				run.stopped = true
				detail = routerFailure(upstreamError{int(status)}, detail)
			default:
				detail = fmt.Sprintf("The image provider returned HTTP %d.", status)
			}
		}
		g.report(step, "Could not create "+label, detail+" Kept the layout fallback.", artSkill)
		return ""
	}
	run.assets[id] = result
	g.report(step, "Created "+label, model.ID+" · Embedded in the page for preview and export.", artSkill)
	return result
}
