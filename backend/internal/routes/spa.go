package routes

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// Vite puts a content hash in every file name under /assets, so a name never gets new content.
	cacheForever = "public, max-age=31536000, immutable"
	// Browsers may keep the file but must ask whether it changed before each use. Without this
	// they guess how long to keep it, and phones can show an old version for days.
	cacheRevalidate = "no-cache"
	cacheNever      = "no-store"
)

// serveSPA serves the built web app. Unknown paths get index.html, except under the API,
// the webhook, the addresses for assistants and /assets.
func serveSPA(staticDir string) gin.HandlerFunc {
	absRoot, err := filepath.Abs(staticDir)
	if err != nil {
		absRoot = filepath.Clean(staticDir)
	}
	indexPath := filepath.Join(absRoot, "index.html")

	return func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if isUnder(reqPath, "/api") || isUnder(reqPath, "/webhook") || isUnder(reqPath, MCPPath) ||
			isUnder(reqPath, oauthPath) || isUnder(reqPath, wellKnownPath) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		cleaned := filepath.Clean("/" + reqPath)
		target := filepath.Join(absRoot, strings.TrimPrefix(cleaned, "/"))
		rel, err := filepath.Rel(absRoot, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		isAsset := isUnder(cleaned, "/assets")
		if info, err := os.Stat(target); err == nil && !info.IsDir() && target != indexPath {
			if isAsset {
				c.Header("Cache-Control", cacheForever)
			} else {
				c.Header("Cache-Control", cacheRevalidate)
			}
			c.File(target)
			return
		}

		// A file from an older build. Answering with index.html would let browsers keep a page
		// under a script's URL; a 404 makes the app reload itself (frontend/src/lib/staleBuild.ts).
		if isAsset {
			c.Header("Cache-Control", cacheNever)
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		serveIndex(c, indexPath)
	}
}

// serveIndex compares index.html by content and not by date, so going back to an older
// release is noticed as well.
func serveIndex(c *gin.Context, indexPath string) {
	page, err := os.ReadFile(indexPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	sum := sha256.Sum256(page)
	c.Header("Cache-Control", cacheRevalidate)
	c.Header("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	http.ServeContent(c.Writer, c.Request, "index.html", time.Time{}, bytes.NewReader(page))
}

func isUnder(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}
