package taskmessage

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"fmt"
)

const (
	maxImageSide   = 4096
	maxImagePixels = 4 << 20
)

var ErrImageTooLarge = errors.New("image too large")

// Проверка на корректность картинки.
func DecodeTaskImage(input TaskInput) (image.Image, error) {
	if input.Filter.Name != "Negative" {
		return nil, errors.New("unsupported filter")
	}
	if input.Image == "" {
		return nil, errors.New("image is required")
	}

	data, err := base64.StdEncoding.DecodeString(input.Image)
	if err != nil {
		return nil, errors.New("image must be base64-encoded")
	}

	// Проверка размерности.
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("image must be a valid PNG")
	}

	if cfg.Width > maxImageSide || cfg.Height > maxImageSide ||
		int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, fmt.Errorf(
			"%w: maximum %d pixels per side and %d pixels total",
			ErrImageTooLarge, maxImageSide, maxImagePixels,
		)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("image must be a valid PNG")
	}
	return img, nil
}