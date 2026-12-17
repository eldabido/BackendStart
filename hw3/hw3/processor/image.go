package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"task-service1/internal/taskmessage"
)

func processImage(input taskmessage.TaskInput) (string, error) {
	if input.Filter.Name != "Negative" {
		return "", fmt.Errorf("unsupported filter: %q", input.Filter.Name)
	}

	data, err := base64.StdEncoding.DecodeString(input.Image)
	if err != nil {
		return "", fmt.Errorf("decode base64 image: %w", err)
	}

	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("decode PNG: %w", err)
	}

	bounds := src.Bounds()
	dst := image.NewNRGBA(bounds)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			pixel.R = 255 - pixel.R
			pixel.G = 255 - pixel.G
			pixel.B = 255 - pixel.B
			dst.SetNRGBA(x, y, pixel)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return "", fmt.Errorf("encode PNG: %w", err)
	}

	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}