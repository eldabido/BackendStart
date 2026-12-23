package taskmessage

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
)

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

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("image must be a valid PNG")
	}
	return img, nil
}