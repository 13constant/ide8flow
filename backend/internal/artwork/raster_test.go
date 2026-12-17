package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResizesAndStripsMetadata(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 2400, 400))); err != nil {
		t.Fatal(err)
	}
	data.WriteString("private trailing data")
	result, err := raster(context.Background(), base64.StdEncoding.EncodeToString(data.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	encoded, ok := strings.CutPrefix(result, "data:image/png;base64,")
	if !ok {
		t.Fatal("transparency lost")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || bytes.Contains(raw, []byte("private trailing data")) {
		t.Fatal("unexpected image content")
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Size() != image.Pt(1920, 320) {
		t.Fatal("incorrect image dimensions")
	}
}

func TestRejectsNonRasterAndOversizedOutput(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 8193, 1))); err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{data.Bytes(), []byte("<svg/>"), []byte("not an image")} {
		if _, err := raster(context.Background(), base64.StdEncoding.EncodeToString(b)); err == nil {
			t.Fatal("accepted invalid image")
		}
	}
}

func TestNeverFollowsReturnedImageURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images" || r.Method != "POST" {
			t.Error("unexpected outbound request")
			return
		}
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte("aspect_ratio")) {
			t.Error("sent unsupported ratio")
		}
		io.WriteString(w, `{"data":[{"url":"http://`+r.Host+`/private"}]}`)
	}))
	defer server.Close()
	c := Client{URL: server.URL, HTTP: server.Client()}
	if _, err := c.Generate(context.Background(), "test", Model{ID: "example/image"}, "a red cup", "3:4"); err == nil {
		t.Fatal("accepted URL")
	}
}
