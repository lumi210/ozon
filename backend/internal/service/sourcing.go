package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	xdraw "golang.org/x/image/draw"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"net/http"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
	"sort"
	"strings"
	"time"
)

type SourceCrop struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func ValidSourceCrop(c SourceCrop) bool {
	return c.X >= 0 && c.Y >= 0 && c.Width >= 0.05 && c.Height >= 0.05 && c.X+c.Width <= 1.00001 && c.Y+c.Height <= 1.00001
}
func SourceJPEG(original image.Image, c SourceCrop) ([]byte, error) {
	if !ValidSourceCrop(c) {
		return nil, apperr.Bad("主体框选区域无效，请重新框选")
	}
	b := original.Bounds()
	rect := image.Rect(b.Min.X+int(c.X*float64(b.Dx())), b.Min.Y+int(c.Y*float64(b.Dy())), b.Min.X+int((c.X+c.Width)*float64(b.Dx())), b.Min.Y+int((c.Y+c.Height)*float64(b.Dy()))).Intersect(b)
	if rect.Dx() < 8 || rect.Dy() < 8 {
		return nil, apperr.Bad("主体区域太小")
	}
	width, height := rect.Dx(), rect.Dy()
	if width > 800 || height > 800 {
		factor := 800 / float64(max(width, height))
		width = int(float64(width) * factor)
		height = int(float64(height) * factor)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), original, rect, draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, canvas, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// A conservative colour-component suggestion. Never label this as semantic AI
// detection: marketing text, people and multicolour backgrounds need review.
func SuggestSourceCrop(original image.Image) SourceCrop {
	full := SourceCrop{Width: 1, Height: 1}
	b := original.Bounds()
	w := 180
	h := max(1, b.Dy()*w/b.Dx())
	if h > 240 {
		h = 240
		w = max(1, b.Dx()*h/b.Dy())
	}
	thumb := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), original, b, draw.Src, nil)
	mask := make([]bool, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, _ := thumb.At(x, y).RGBA()
			hi := max(r, g, bl)
			lo := min(r, g, bl)
			mask[y*w+x] = hi-lo > 11000 && hi > 15000
		}
	}
	seen := make([]bool, len(mask))
	best := image.Rectangle{}
	bestN := 0
	for i, yes := range mask {
		if !yes || seen[i] {
			continue
		}
		queue := []int{i}
		seen[i] = true
		rect := image.Rect(i%w, i/w, i%w+1, i/w+1)
		n := 0
		for head := 0; head < len(queue); head++ {
			p := queue[head]
			x, y := p%w, p/w
			n++
			rect = rect.Union(image.Rect(x, y, x+1, y+1))
			for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				xx, yy := x+d[0], y+d[1]
				if xx >= 0 && xx < w && yy >= 0 && yy < h {
					j := yy*w + xx
					if mask[j] && !seen[j] {
						seen[j] = true
						queue = append(queue, j)
					}
				}
			}
		}
		if n > bestN {
			bestN = n
			best = rect
		}
	}
	if bestN < w*h/25 || best.Dx() < w/7 || best.Dy() < h/7 || best.Dx()*best.Dy() > w*h*8/10 {
		return full
	}
	pad := max(3, min(w, h)/25)
	best = best.Inset(-pad).Intersect(thumb.Bounds())
	return SourceCrop{X: float64(best.Min.X) / float64(w), Y: float64(best.Min.Y) / float64(h), Width: float64(best.Dx()) / float64(w), Height: float64(best.Dy()) / float64(h)}
}
func DecodeSourceAK(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if decoded, e := base64.RawURLEncoding.DecodeString(strings.TrimRight(raw, "=")); e == nil && len(decoded) > 32 {
		raw = string(decoded)
	}
	if len(raw) <= 32 || len(raw) > 4096 || strings.ContainsAny(raw, "\r\n") {
		return "", "", apperr.Bad("1688搜图AK格式无效")
	}
	return raw[32:], raw[:32], nil
}

const sourceAPIPath = "/api/alibaba.1688.find.product/1.0.0/github"

func SourceHeaders(id, secret string, body []byte, stamp, nonce string) map[string]string {
	digest := md5.Sum(body)
	md := base64.StdEncoding.EncodeToString(digest[:])
	headers := map[string]string{"x-csk-ak": id, "x-csk-time": stamp, "x-csk-nonce": nonce, "x-csk-content-md5": md, "x-csk-version": "1.7.0"}
	keys := []string{}
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	canonical := ""
	for _, k := range keys {
		canonical += k + ":" + headers[k] + "\n"
	}
	data := "POST\n" + md + "\napplication/json\n" + stamp + "\n" + canonical + sourceAPIPath
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	headers["x-csk-sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	headers["Content-Type"] = "application/json"
	headers["x-skill-code"] = "1688-product-find"
	headers["x-skill-version"] = "1.7.0"
	return headers
}
func SearchSourceProducts(ctx context.Context, client *http.Client, base, rawAK string, jpegData []byte, sortType string) ([]map[string]any, error) {
	id, secret, err := DecodeSourceAK(rawAK)
	if err != nil {
		return nil, err
	}
	switch sortType {
	case "", "price_asc", "price_desc", "sold_desc", "yx_desc":
	default:
		return nil, apperr.Bad("排序方式无效")
	}
	body, _ := json.Marshal(map[string]any{"imgBase64": base64.StdEncoding.EncodeToString(jpegData), "pageSize": 20, "purchaseAmount": 1, "scoreLevel": "high", "tags": "4306497", "sortType": sortType})
	req, err := http.NewRequestWithContext(ctx, "POST", base+sourceAPIPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for key, value := range SourceHeaders(id, secret, body, fmt.Sprint(time.Now().Unix()), cryptox.Random(8)) {
		req.Header.Set(key, value)
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, apperr.New(502, "SOURCE_UNAVAILABLE", "1688搜图连接失败，请稍后重试")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return nil, apperr.New(502, "SOURCE_RESPONSE", "1688搜图响应异常")
	}
	if response.StatusCode != 200 {
		return nil, apperr.New(422, "SOURCE_AUTH_OR_LIMIT", fmt.Sprintf("1688搜图未完成（HTTP %d），请检查搜图授权及额度", response.StatusCode))
	}
	var envelope struct {
		Success *bool           `json:"success"`
		Code    string          `json:"msgCode"`
		Model   json.RawMessage `json:"model"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return nil, apperr.New(502, "SOURCE_RESPONSE", "1688搜图响应格式异常")
	}
	if envelope.Success != nil && !*envelope.Success {
		return nil, apperr.New(422, "SOURCE_REJECTED", "1688未接受搜图请求，请检查授权、额度和账号状态")
	}
	raw := envelope.Model
	if len(raw) == 0 || string(raw) == "null" {
		raw = envelope.Data
	}
	var result struct {
		Data []map[string]any `json:"data"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil || result.Data == nil {
		return nil, apperr.New(502, "SOURCE_RESPONSE", "1688未返回商品列表")
	}
	rows := []map[string]any{}
	for _, r := range result.Data {
		row := map[string]any{}
		for _, field := range []string{"itemId", "title", "imageUrl", "detailUrl", "score", "currentPrice", "skuTitle", "company", "soldOut", "quantityBegin", "yxIndex", "serviceInfos", "sellingPoints"} {
			row[field] = r[field]
		}
		rows = append(rows, row)
	}
	return rows, nil
}
