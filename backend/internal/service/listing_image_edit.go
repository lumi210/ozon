package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/url"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

type ListingImageEdit struct {
	Ratio      string     `json:"ratio"`
	Fit        string     `json:"fit"`
	Background string     `json:"background"`
	Rotate     int        `json:"rotate"`
	Flip       bool       `json:"flip"`
	Brightness float64    `json:"brightness"`
	Contrast   float64    `json:"contrast"`
	Saturation float64    `json:"saturation"`
	Crop       *ImageCrop `json:"crop"`
}
type ImageCrop struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Reuse owned originals even after their listing URL expires. Never read a
// different tenant's local file through its public URL.
func (a *App) ListingImageSource(user uint64, source string) (string, error) {
	parsed, e := url.Parse(source)
	if e != nil {
		return "", apperr.Bad("图片地址无效")
	}
	base, _ := url.Parse(a.Config.PublicURL)
	if base != nil && parsed.Host == base.Host && strings.HasPrefix(parsed.Path, "/files/") {
		key := strings.TrimPrefix(parsed.Path, "/files/")
		if (!strings.HasPrefix(key, fmt.Sprintf("%d/upload/", user)) && !strings.HasPrefix(key, fmt.Sprintf("%d/watermark/", user))) || strings.Contains(key, "..") || strings.ContainsAny(key, "\\:") {
			return "", apperr.Forbidden()
		}
		return key, nil
	}
	return source, nil
}
func (edit ListingImageEdit) Validate() error {
	if edit.Ratio != "" && edit.Ratio != "original" && edit.Ratio != "3:4" && edit.Ratio != "1:1" && edit.Ratio != "4:3" {
		return apperr.Bad("不支持的图片比例")
	}
	if edit.Fit != "" && edit.Fit != "contain" && edit.Fit != "cover" {
		return apperr.Bad("请选择留白适配或居中裁剪")
	}
	if edit.Rotate != 0 && edit.Rotate != 90 && edit.Rotate != 180 && edit.Rotate != 270 {
		return apperr.Bad("旋转角度无效")
	}
	for _, v := range []float64{edit.Brightness, edit.Contrast, edit.Saturation} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < -100 || v > 100 {
			return apperr.Bad("图片调整范围为-100至100")
		}
	}
	if edit.Background != "" {
		if len(edit.Background) != 7 || edit.Background[0] != '#' {
			return apperr.Bad("背景颜色无效")
		}
		if _, e := strconv.ParseUint(edit.Background[1:], 16, 24); e != nil {
			return apperr.Bad("背景颜色无效")
		}
	}
	if c := edit.Crop; c != nil {
		for _, v := range []float64{c.X, c.Y, c.Width, c.Height} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return apperr.Bad("裁剪范围无效")
			}
		}
		if c.X < 0 || c.Y < 0 || c.Width <= 0 || c.Height <= 0 || c.X+c.Width > 100.00001 || c.Y+c.Height > 100.00001 {
			return apperr.Bad("裁剪区域须在图片范围内")
		}
	}
	return nil
}
func RenderListingImage(original image.Image, edit ListingImageEdit) (image.Image, error) {
	if e := edit.Validate(); e != nil {
		return nil, e
	}
	edit = edit.preserveThreeByFour()
	bounds := original.Bounds()
	if c := edit.Crop; c != nil {
		x := bounds.Min.X + int(float64(bounds.Dx())*c.X/100)
		y := bounds.Min.Y + int(float64(bounds.Dy())*c.Y/100)
		w := max(1, int(float64(bounds.Dx())*c.Width/100))
		h := max(1, int(float64(bounds.Dy())*c.Height/100))
		bounds = image.Rect(x, y, min(bounds.Max.X, x+w), min(bounds.Max.Y, y+h))
	}
	sw, sh := bounds.Dx(), bounds.Dy()
	w, h := sw, sh
	if edit.Rotate == 90 || edit.Rotate == 270 {
		w, h = h, w
	}
	// Bound working memory before rotation and colour adjustment.
	if w > 2400 || h > 2400 {
		scale := math.Min(2400/float64(sw), 2400/float64(sh))
		scaled := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(sw)*scale)), max(1, int(float64(sh)*scale))))
		xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), original, bounds, draw.Src, nil)
		original = scaled
		bounds = scaled.Bounds()
		sw, sh = bounds.Dx(), bounds.Dy()
		w, h = sw, sh
		if edit.Rotate == 90 || edit.Rotate == 270 {
			w, h = h, w
		}
	}
	transformed := image.NewNRGBA(image.Rect(0, 0, w, h))
	clamp := func(v float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(255, v)))) }
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			pixel := color.NRGBAModel.Convert(original.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			r, g, b := float64(pixel.R), float64(pixel.G), float64(pixel.B)
			luma := 0.2126*r + 0.7152*g + 0.0722*b
			adjust := func(v float64) uint8 {
				v = luma + (v-luma)*(1+edit.Saturation/100)
				v = (v-127.5)*(1+edit.Contrast/100) + 127.5 + edit.Brightness*2.55
				return clamp(v)
			}
			pixel.R, pixel.G, pixel.B = adjust(r), adjust(g), adjust(b)
			dx, dy := x, y
			switch edit.Rotate {
			case 90:
				dx, dy = sh-1-y, x
			case 180:
				dx, dy = sw-1-x, sh-1-y
			case 270:
				dx, dy = y, sw-1-x
			}
			if edit.Flip {
				dx = w - 1 - dx
			}
			transformed.SetNRGBA(dx, dy, pixel)
		}
	}
	ow, oh := w, h
	switch edit.Ratio {
	case "3:4":
		ow, oh = 900, 1200
	case "1:1":
		ow, oh = 1200, 1200
	case "4:3":
		ow, oh = 1200, 900
	}
	output := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	ink := color.NRGBA{255, 255, 255, 255}
	if edit.Background != "" {
		v, _ := strconv.ParseUint(edit.Background[1:], 16, 24)
		ink = color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	}
	draw.Draw(output, output.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	src := transformed.Bounds()
	dest := output.Bounds()
	if edit.Ratio != "" && edit.Ratio != "original" {
		if edit.Fit == "cover" {
			target := float64(ow) / float64(oh)
			if float64(w)/float64(h) > target {
				cw := max(1, int(float64(h)*target))
				src = image.Rect((w-cw)/2, 0, (w-cw)/2+cw, h)
			} else {
				ch := max(1, int(float64(w)/target))
				src = image.Rect(0, (h-ch)/2, w, (h-ch)/2+ch)
			}
		} else {
			scale := math.Min(float64(ow)/float64(w), float64(oh)/float64(h))
			dw, dh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
			dest = image.Rect((ow-dw)/2, (oh-dh)/2, (ow-dw)/2+dw, (oh-dh)/2+dh)
		}
	}
	xdraw.ApproxBiLinear.Scale(output, dest, transformed, src, draw.Over, nil)
	return output, nil
}
func (a *App) EditListingImages(ctx context.Context, user uint64, sources []string, edit ListingImageEdit) ([]string, error) {
	if len(sources) < 1 || len(sources) > 15 {
		return nil, apperr.Bad("请选择1至15张图片")
	}
	if e := edit.Validate(); e != nil {
		return nil, e
	}
	edit = edit.preserveThreeByFour()
	output := []string{}
	for _, source := range sources {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		source, e := a.ListingImageSource(user, source)
		if e != nil {
			return nil, e
		}
		original, e := a.ReadImage(ctx, user, source)
		if e != nil {
			return nil, e
		}
		result, e := RenderListingImage(original, edit)
		if e != nil {
			return nil, e
		}
		var encoded bytes.Buffer
		if e = png.Encode(&encoded, result); e != nil {
			return nil, e
		}
		if encoded.Len() > 10<<20 {
			return nil, apperr.Bad("处理后图片超过10MB")
		}
		key, e := a.StoreFile(user, "upload", encoded.Bytes(), ".png")
		if e != nil {
			return nil, e
		}
		media := model.MediaRecord{UserID: user, Type: "image", Source: "upload", URL: key, MetaJSON: model.Encode(map[string]any{"operation": "manual_edit", "edit": edit, "width": result.Bounds().Dx(), "height": result.Bounds().Dy()})}
		if e = a.DB.WithContext(ctx).Create(&media).Error; e != nil {
			return nil, e
		}
		output = append(output, a.ListingMediaURL(user, key))
	}
	return output, nil
}

// Three-by-four conversion keeps every source edge, including text. Enforce
// this for old clients that may still submit cover or a crop rectangle.
func (edit ListingImageEdit) preserveThreeByFour() ListingImageEdit {
	if edit.Ratio == "3:4" {
		edit.Fit = "contain"
		edit.Crop = nil
	}
	return edit
}
