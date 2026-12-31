package service

import (
	"bytes"
	"context"
	"fmt"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/httpx"
)

func (a *App) ReadImage(ctx context.Context, userID uint64, source string) (image.Image, error) {
	var data []byte
	var err error
	if strings.HasPrefix(source, fmt.Sprintf("%d/", userID)) && !strings.ContainsAny(source, "\\:") && !strings.Contains(source, "..") {
		base, _ := filepath.Abs(filepath.Join(a.Config.DataDir, "files"))
		path, _ := filepath.Abs(filepath.Join(base, filepath.FromSlash(source)))
		if !strings.HasPrefix(path, base+string(os.PathSeparator)) {
			return nil, apperr.Forbidden()
		}
		data, err = os.ReadFile(path)
	} else {
		if err := httpx.ValidateURL(source); err != nil {
			return nil, apperr.Bad(err.Error())
		}
		req, err := http.NewRequestWithContext(ctx, "GET", source, nil)
		if err != nil {
			return nil, err
		}
		response, err := httpx.SafeClient().Do(req)
		if err != nil {
			return nil, apperr.New(422, "IMAGE_UNAVAILABLE", "图片无法安全访问")
		}
		defer response.Body.Close()
		if response.StatusCode != 200 {
			return nil, apperr.New(422, "IMAGE_UNAVAILABLE", "图片服务器未返回成功状态")
		}
		data, err = io.ReadAll(io.LimitReader(response.Body, (10<<20)+1))
	}
	if err != nil {
		return nil, err
	}
	if len(data) > 10<<20 {
		return nil, apperr.Bad("图片不能超过 10MB")
	}
	conf, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || conf.Width < 1 || conf.Height < 1 || int64(conf.Width)*int64(conf.Height) > 40000000 {
		return nil, apperr.Bad("图片无效或超过 4000 万像素")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	return decoded, err
}

func (a *App) executeWatermark(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	db := a.DB.WithContext(ctx)
	var template model.WatermarkTemplate
	if err := Owned(db, "watermark_template", task.UserID).Where("id = ?", Uint(job.Params["template_id"])).Take(&template).Error; err != nil {
		return nil, apperr.Missing()
	}
	if err := CheckIDs(db, job.Resource, task.UserID, []uint64{item.TargetID}); err != nil {
		return nil, err
	}
	sources := []string{}
	if job.Resource == "product" {
		var product model.Product
		if err := db.First(&product, item.TargetID).Error; err != nil {
			return nil, err
		}
		_ = Decode(product.ImagesJSON, &sources)
		if len(sources) == 0 && product.PrimaryImage != "" {
			sources = append(sources, product.PrimaryImage)
		}
	} else {
		var media model.MediaRecord
		if err := db.First(&media, item.TargetID).Error; err != nil {
			return nil, err
		}
		sources = append(sources, media.URL)
	}
	if len(sources) == 0 || len(sources) > 50 {
		return nil, apperr.Bad("需要 1～50 张商品图片")
	}
	images, err := a.ApplyWatermarkImages(ctx, task.UserID, template, sources)
	if err != nil {
		return nil, err
	}
	output := []any{}
	for _, key := range images {
		output = append(output, map[string]any{"path": key})
	}
	return map[string]any{"images": output, "generated_at": time.Now().UTC()}, nil
}

// ApplyWatermarkImages shares the same renderer with listing image preparation.
func (a *App) ApplyWatermarkImages(ctx context.Context, userID uint64, template model.WatermarkTemplate, sources []string) ([]string, error) {
	output := []any{}
	for _, source := range sources {
		original, err := a.ReadImage(ctx, userID, source)
		if err != nil {
			return nil, err
		}
		var overlay image.Image
		if template.Type == "image" {
			overlay, err = a.ReadImage(ctx, userID, template.ImageURL)
			if err != nil {
				return nil, err
			}
			width := int(float64(original.Bounds().Dx()) * template.Scale.InexactFloat64())
			if width < 1 {
				return nil, apperr.Bad("水印缩放比例太小")
			}
			height := width * overlay.Bounds().Dy() / overlay.Bounds().Dx()
			if height < 1 {
				height = 1
			}
			if height > original.Bounds().Dy() {
				return nil, apperr.Bad("水印尺寸超过原图")
			}
			scaled := image.NewRGBA(image.Rect(0, 0, width, height))
			xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), overlay, overlay.Bounds(), draw.Over, nil)
			overlay = scaled
		} else {
			fontData := goregular.TTF
			if a.Config.WatermarkFont != "" {
				fontData, err = os.ReadFile(a.Config.WatermarkFont)
				if err != nil {
					return nil, err
				}
			}
			parsed, err := opentype.Parse(fontData)
			if err != nil {
				return nil, err
			}
			size := template.FontSize
			if size < 8 || size > 200 {
				return nil, apperr.Bad("文字水印字号须为 8～200")
			}
			face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
			if err != nil {
				return nil, err
			}
			for _, r := range template.Content {
				if _, ok := face.GlyphAdvance(r); !ok {
					face.Close()
					return nil, apperr.Bad("当前水印字体不含所需字符，请配置 WATERMARK_FONT_PATH")
				}
			}
			width := font.MeasureString(face, template.Content).Ceil() + 4
			height := face.Metrics().Height.Ceil() + 4
			layer := image.NewRGBA(image.Rect(0, 0, width, height))
			hex := strings.TrimPrefix(template.Color, "#")
			value, err := strconv.ParseUint(hex, 16, 32)
			if err != nil || len(hex) != 6 {
				face.Close()
				return nil, apperr.Bad("文字颜色须为 #RRGGBB")
			}
			ink := color.RGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 255}
			drawer := font.Drawer{Dst: layer, Src: image.NewUniform(ink), Face: face, Dot: fixed.P(2, face.Metrics().Ascent.Ceil()+2)}
			drawer.DrawString(template.Content)
			face.Close()
			overlay = layer
		}
		if overlay.Bounds().Dx() > original.Bounds().Dx() || overlay.Bounds().Dy() > original.Bounds().Dy() {
			return nil, apperr.Bad("水印内容超出原图")
		}
		bounds := image.Rect(0, 0, original.Bounds().Dx(), original.Bounds().Dy())
		canvas := image.NewRGBA(bounds)
		draw.Draw(canvas, bounds, original, original.Bounds().Min, draw.Src)
		position := template.Position
		if position < 1 || position > 9 {
			return nil, apperr.Bad("水印位置须为 1～9")
		}
		x := (bounds.Dx() - overlay.Bounds().Dx()) * int((position-1)%3) / 2
		y := (bounds.Dy() - overlay.Bounds().Dy()) * int((position-1)/3) / 2
		alpha := template.Opacity.InexactFloat64()
		if alpha < 0 || alpha > 1 {
			return nil, apperr.Bad("透明度须为 0～1")
		}
		target := overlay.Bounds().Add(image.Pt(x, y))
		draw.DrawMask(canvas, target, overlay, overlay.Bounds().Min, image.NewUniform(color.Alpha{A: uint8(alpha * 255)}), image.Point{}, draw.Over)
		var content bytes.Buffer
		if err := png.Encode(&content, canvas); err != nil {
			return nil, err
		}
		key, err := a.StoreFile(userID, "watermark", content.Bytes(), ".png")
		if err != nil {
			return nil, err
		}
		if err := a.DB.WithContext(ctx).Create(&model.WatermarkLog{UserID: userID, TemplateID: template.ID, OriginalURL: source, ResultURL: key, FileSize: int64(content.Len()), WatermarkInfo: template.Name}).Error; err != nil {
			return nil, err
		}
		output = append(output, map[string]any{"path": key})
	}
	keys := make([]string, 0, len(output))
	for _, value := range output {
		keys = append(keys, Str(Map(value)["path"]))
	}
	return keys, nil
}
