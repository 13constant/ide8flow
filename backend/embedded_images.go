package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// Uploaded page assets already belong to the document. Give the language
// model stable local paths for them, so a routine copy edit does not tokenize
// megabytes of binary data. Only explicit reference attachments are vision
// input. This mapping is private to one completion, including continuations.
var embeddedRaster = regexp.MustCompile("(?i)data:image/(png|webp|jpe?g|gif);base64,[a-z0-9+/]+=*")
var imageAlias = regexp.MustCompile("ide8flow-asset-[a-f0-9]{32}[.](png|webp|jpe?g|gif)")

type embeddedImages map[string][]string

func (assets embeddedImages) compact(text string) string {
	if !strings.Contains(text, ";base64,") {
		return text
	}
	return embeddedRaster.ReplaceAllStringFunc(text, func(uri string) string {
		sum := sha256.Sum256([]byte(uri))
		format, _, _ := strings.Cut(uri[len("data:image/"):], ";")
		alias := "ide8flow-asset-" + hex.EncodeToString(sum[:16]) + "." + strings.ToLower(format)
		assets[alias] = append(assets[alias], uri)
		return alias
	})
}

func (assets embeddedImages) restore(response string) string {
	// Restore at most as many occurrences as were supplied, even if a model
	// repeats the path indefinitely. Leave unrelated code and text untouched.
	return imageAlias.ReplaceAllStringFunc(response, func(name string) string {
		files := assets[name]
		if len(files) == 0 {
			return name
		}
		assets[name] = files[1:]
		return files[0]
	})
}
