package service

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestListingImageEditingPreservesProductWithPaddingAndRotatesPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, A: 255})
		}
	}
	src.SetNRGBA(0, 0, color.NRGBA{G: 200, A: 255})
	rotated, e := RenderListingImage(src, ListingImageEdit{Rotate: 90})
	if e != nil {
		t.Fatal(e)
	}
	if rotated.Bounds().Dx() != 2 || rotated.Bounds().Dy() != 4 {
		t.Fatal(rotated.Bounds())
	}
	if color.NRGBAModel.Convert(rotated.At(1, 0)).(color.NRGBA).G != 200 {
		t.Fatal("rotation misplaced source pixels")
	}
	padded, e := RenderListingImage(src, ListingImageEdit{Ratio: "3:4", Fit: "contain"})
	if e != nil {
		t.Fatal(e)
	}
	if padded.Bounds().Dx() != 900 || padded.Bounds().Dy() != 1200 {
		t.Fatal(padded.Bounds())
	}
	if color.NRGBAModel.Convert(padded.At(450, 0)).(color.NRGBA).R != 255 {
		t.Fatal("padding must preserve white canvas")
	}
	if color.NRGBAModel.Convert(padded.At(450, 600)).(color.NRGBA).R != 200 {
		t.Fatal("product disappeared")
	}
	gray, e := RenderListingImage(src, ListingImageEdit{Saturation: -100, Crop: &ImageCrop{X: 50, Y: 0, Width: 50, Height: 100}})
	if e != nil {
		t.Fatal(e)
	}
	p := color.NRGBAModel.Convert(gray.At(0, 0)).(color.NRGBA)
	if gray.Bounds().Dx() != 2 || p.R != p.G || p.G != p.B {
		t.Fatal("crop or saturation failed")
	}
	for _, edit := range []ListingImageEdit{{Ratio: "16:9"}, {Rotate: 45}, {Brightness: math.NaN()}, {Background: "#xyzxyz"}, {Crop: &ImageCrop{X: 50, Width: 90, Height: 100}}} {
		if _, e := RenderListingImage(src, edit); e == nil {
			t.Fatal("invalid edit accepted", edit)
		}
	}
}

func TestListingImageThreeByFourPreservesEveryEdgeEvenForOldCropRequests(t *testing.T) {
	for _, size := range []image.Point{{900, 900}, {900, 600}, {300, 1200}} {
		src := image.NewNRGBA(image.Rect(0, 0, size.X, size.Y))
		for y := 0; y < size.Y; y++ {
			for x := 0; x < size.X; x++ {
				// Distinct marks along all four edges stand in for edge text.
				ink := color.NRGBA{255, 255, 255, 255}
				if x < 12 {
					ink = color.NRGBA{200, 0, 0, 255}
				}
				if x >= size.X-12 {
					ink = color.NRGBA{0, 180, 0, 255}
				}
				if y < 12 {
					ink = color.NRGBA{0, 0, 200, 255}
				}
				if y >= size.Y-12 {
					ink = color.NRGBA{120, 0, 140, 255}
				}
				src.SetNRGBA(x, y, ink)
			}
		}
		output, err := RenderListingImage(src, ListingImageEdit{Ratio: "3:4", Fit: "cover", Crop: &ImageCrop{X: 10, Y: 10, Width: 80, Height: 80}})
		if err != nil {
			t.Fatal(err)
		}
		if output.Bounds() != image.Rect(0, 0, 900, 1200) {
			t.Fatal(output.Bounds())
		}
		offset := image.Pt((900-size.X)/2, (1200-size.Y)/2)
		for y := 0; y < size.Y; y++ {
			for x := 0; x < size.X; x++ {
				got := color.NRGBAModel.Convert(output.At(x+offset.X, y+offset.Y)).(color.NRGBA)
				if got != src.NRGBAAt(x, y) {
					t.Fatalf("%v source content changed at %d,%d: %v", size, x, y, got)
				}
			}
		}
	}
}
