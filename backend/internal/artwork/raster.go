package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Limit peak decode memory independently of the number of text workers.
var decodeSlot = make(chan struct{}, 1)

func raster(ctx context.Context, encoded string) (string, error) {
	select {
	case decodeSlot <- struct{}{}:
		defer func() { <-decodeSlot }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	decoded := base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(encoded))
	cfg, format, err := image.DecodeConfig(decoded)
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16<<20 {
		return "", errors.New("unsupported raster")
	}
	// Re-encode validated pixels, stripping embedded metadata and trailing data.
	img, _, err := image.Decode(base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(encoded)))
	if err != nil {
		return "", err
	}
	const longSide = 1920
	if longest := max(cfg.Width, cfg.Height); longest > longSide {
		dst := image.NewNRGBA(image.Rect(0, 0, max(1, cfg.Width*longSide/longest), max(1, cfg.Height*longSide/longest)))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = dst
	}
	var out bytes.Buffer
	mime := "jpeg"
	if opaque, ok := img.(interface{ Opaque() bool }); ok && !opaque.Opaque() {
		mime = "png"
		err = png.Encode(&out, img)
	} else {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 91})
	}
	if err != nil {
		return "", err
	}
	return "data:image/" + mime + ";base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}
