package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ozon-erp/backend/pkg/cryptox"
)

func (a *App) StoreFile(userID uint64, kind string, content []byte, extension string) (string, error) {
	key := fmt.Sprintf("%d/%s/%s/%s%s", userID, kind, time.Now().UTC().Format("20060102"), cryptox.Random(16), extension)
	path := filepath.Join(a.Config.DataDir, "files", filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, content, 0600); err != nil {
		return "", err
	}
	return key, nil
}
func (a *App) fileSignature(key, expires string) string {
	h := hmac.New(sha256.New, a.Config.JWTSecret)
	h.Write([]byte("download:" + key + ":" + expires))
	return hex.EncodeToString(h.Sum(nil))
}
func (a *App) SignedURL(userID uint64, key string) string {
	if !strings.HasPrefix(key, strconv.FormatUint(userID, 10)+"/") {
		return ""
	}
	expires := strconv.FormatInt(time.Now().UTC().Add(5*time.Minute).Unix(), 10)
	return strings.TrimRight(a.Config.PublicURL, "/") + "/files/" + key + "?expires=" + url.QueryEscape(expires) + "&signature=" + a.fileSignature(key, expires)
}

// Listing images need to remain fetchable while Ozon processes its asynchronous import.
func (a *App) listingImageURL(userID uint64, key string) string {
	if !strings.HasPrefix(key, fmt.Sprintf("%d/watermark/", userID)) {
		return ""
	}
	expires := strconv.FormatInt(time.Now().UTC().Add(7*24*time.Hour).Unix(), 10)
	return strings.TrimRight(a.Config.PublicURL, "/") + "/files/" + key + "?expires=" + expires + "&signature=" + a.fileSignature("listing-image:"+key, expires)
}

func (a *App) ListingImageURL(userID uint64, key string) string {
	return a.listingImageURL(userID, key)
}

// Uploaded listing media is signed separately from ordinary five-minute downloads.
func (a *App) ListingMediaURL(userID uint64, key string) string {
	if !strings.HasPrefix(key, fmt.Sprintf("%d/upload/", userID)) {
		return ""
	}
	expires := strconv.FormatInt(time.Now().UTC().Add(7*24*time.Hour).Unix(), 10)
	return strings.TrimRight(a.Config.PublicURL, "/") + "/files/" + key + "?expires=" + expires + "&signature=" + a.fileSignature("listing-media:"+key, expires)
}
func (a *App) VerifyFile(key, expires, signature string) (string, error) {
	exp, err := strconv.ParseInt(expires, 10, 64)
	listingImage := strings.Contains(key, "/watermark/") && hmac.Equal([]byte(signature), []byte(a.fileSignature("listing-image:"+key, expires)))
	listingMedia := strings.Contains(key, "/upload/") && hmac.Equal([]byte(signature), []byte(a.fileSignature("listing-media:"+key, expires)))
	limit := time.Now().Add(6 * time.Minute)
	if listingImage || listingMedia {
		limit = time.Now().Add(7*24*time.Hour + time.Minute)
	}
	if err != nil || exp < time.Now().Unix() || exp > limit.Unix() {
		return "", fmt.Errorf("下载链接已过期")
	}
	if !listingImage && !listingMedia && !hmac.Equal([]byte(signature), []byte(a.fileSignature(key, expires))) {
		return "", fmt.Errorf("下载签名无效")
	}
	if strings.Contains(key, "\\") || strings.Contains(key, "..") || strings.Contains(key, ":") || strings.HasPrefix(key, "/") {
		return "", fmt.Errorf("无效文件路径")
	}
	base, err := filepath.Abs(filepath.Join(a.Config.DataDir, "files"))
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(filepath.Join(base, filepath.FromSlash(key)))
	if err != nil || !strings.HasPrefix(path, base+string(os.PathSeparator)) {
		return "", fmt.Errorf("无效文件路径")
	}
	return path, nil
}
