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

// processImage применяет фильтр к PNG и возвращает результат в Base64.
func processImage(input taskmessage.TaskInput) (string, error) {
	// Проверка.
	src, err := taskmessage.DecodeTaskImage(input)
	if err != nil {
		return "", err
	}
	// Создаём отдельное изображение для результата.
	bounds := src.Bounds()
	dst := image.NewNRGBA(bounds)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			// Приводим цвет пикселя к с R, G, B и A.
			pixel := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			pixel.R = 255 - pixel.R
			pixel.G = 255 - pixel.G
			pixel.B = 255 - pixel.B
			dst.SetNRGBA(x, y, pixel)
		}
	}
	// Кодируем изменённое изображение в PNG и записываем байты в память.
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return "", fmt.Errorf("encode PNG: %w", err)
	}

	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}