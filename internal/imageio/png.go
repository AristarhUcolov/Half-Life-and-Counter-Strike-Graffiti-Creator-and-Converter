package imageio

import (
	"bytes"
	"image"
	"image/png"
	"os"
)

// EncodePNG encodes a picture as PNG.
func EncodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	return buf.Bytes()
}

// WritePNG saves a picture as a PNG file.
func WritePNG(path string, img image.Image) error {
	return os.WriteFile(path, EncodePNG(img), 0o644)
}
