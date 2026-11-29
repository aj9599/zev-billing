package services

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	qrcode "github.com/skip2/go-qrcode"
)

// swissQRImageDataURL renders the Swiss QR-bill payload as a PNG data URL,
// entirely on the device. Before, the image came from api.qrserver.com, which
// meant every invoice's IBAN, names, addresses and amount were sent to a third
// party, and the PDF had no QR code whenever the Pi was offline.
//
// Per the SIX implementation guidelines: error correction level M, and the
// Swiss cross (7 × 7 mm on a 46 × 46 mm code) in the centre. The quiet zone is
// left to the layout (the payment part keeps 5 mm around the code).
func swissQRImageDataURL(payload string) (string, error) {
	q, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		return "", fmt.Errorf("qr encode: %w", err)
	}
	q.DisableBorder = true

	// 920 px on 46 mm ≈ 508 dpi: crisp in print, and every module lands on
	// whole pixels for the usual Swiss QR versions.
	const size = 920
	base := q.Image(size)

	img := image.NewRGBA(base.Bounds())
	draw.Draw(img, img.Bounds(), base, image.Point{}, draw.Src)
	drawSwissCross(img)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", fmt.Errorf("qr png: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// drawSwissCross paints the Swiss cross into the centre of a square QR image:
// 7/46 of the code width, a thin white frame, a black square and the white
// cross in flag proportions (arms 6 units wide, 7 units long, on 32 units).
func drawSwissCross(img *image.RGBA) {
	w := img.Bounds().Dx()
	outer := w * 7 / 46
	frame := outer / 14 // ≈ 0.5 mm white border
	cx, cy := w/2, w/2

	white := image.NewUniform(color.White)
	black := image.NewUniform(color.Black)

	rect := func(halfW, halfH int) image.Rectangle {
		return image.Rect(cx-halfW, cy-halfH, cx+halfW, cy+halfH)
	}

	draw.Draw(img, rect(outer/2, outer/2), white, image.Point{}, draw.Src)
	inner := outer - 2*frame
	draw.Draw(img, rect(inner/2, inner/2), black, image.Point{}, draw.Src)

	unit := float64(inner) / 32.0
	armHalfW := int(unit * 3)  // arm width 6 units
	armHalfL := int(unit * 10) // 7 + 6 + 7 = 20 units end to end
	draw.Draw(img, rect(armHalfL, armHalfW), white, image.Point{}, draw.Src)
	draw.Draw(img, rect(armHalfW, armHalfL), white, image.Point{}, draw.Src)
}
