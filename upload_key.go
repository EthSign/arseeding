package arseeding

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"github.com/everFinance/arseeding/schema"
	"github.com/gin-gonic/gin"
)

// New orders reference a fingerprint. Old orders may still contain the key itself.
func uploadKeyID(key string) string {
	digest := sha256.Sum256([]byte(key))
	return "sha256:" + hex.EncodeToString(digest[:])
}

// MySQL usually compares text case-insensitively. Keys must match byte-for-byte.
func (w *Wdb) keyColumn(column string) string {
	if w.Db.Dialector.Name() == "mysql" {
		return "BINARY " + column
	}
	return column
}

func (s *Arseeding) requireUploadKey(c *gin.Context) {
	key := c.GetHeader("X-API-KEY")
	valid := false
	if strings.TrimSpace(key) != "" {
		if s.uploadKey != "" {
			valid = subtle.ConstantTimeCompare([]byte(key), []byte(s.uploadKey)) == 1
		} else if s.wdb.legacyKeys {
			var count int64
			err := s.wdb.Db.Model(&schema.ApiKey{}).Where(s.wdb.keyColumn("`key`")+" = ?", key).Count(&count).Error
			if err != nil {
				c.Abort()
				internalErrorResponse(c, "API key lookup failed")
				return
			}
			valid = count > 0
		}
	}
	if !valid {
		c.Abort()
		errorResponse(c, "Wrong X-API-KEY")
	}
}
