// Package session keeps the logins to the panel: the browser holds a random
// token in an HttpOnly cookie, the database holds its hash, the user and the
// expiry. A login ends when it expires, on logout, or when the user's
// credentials change; the panel checks every request against the database.
package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/disp911/space-ui/v3/database"
	"github.com/disp911/space-ui/v3/database/model"
	"github.com/disp911/space-ui/v3/logger"

	"github.com/gin-gonic/gin"
)

const (
	cookieName = "space-ui"
	userKey    = "session.user" // the request's user, once looked up
)

// Login opens a session of user for maxAge and hands the browser its token.
// Every login gets a new token; expired sessions are dropped on the way.
func Login(c *gin.Context, user *model.User, maxAge time.Duration) error {
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)

	db := database.GetDB()
	now := time.Now()
	if err := db.Where("expires <= ?", now.Unix()).Delete(&model.Session{}).Error; err != nil {
		logger.Warning("session: dropping expired sessions:", err)
	}
	s := model.Session{TokenHash: hash(token), UserId: user.Id, Expires: now.Add(maxAge).Unix()}
	if err := db.Create(&s).Error; err != nil {
		return err
	}
	setCookie(c, token, int(maxAge/time.Second))
	c.Set(userKey, user)
	return nil
}

// GetLoginUser returns the user of the request's session, or nil when the
// request carries no live session.
func GetLoginUser(c *gin.Context) *model.User {
	if v, ok := c.Get(userKey); ok {
		return v.(*model.User)
	}
	user := lookup(c)
	c.Set(userKey, user)
	return user
}

// IsLogin reports whether the request carries a live session.
func IsLogin(c *gin.Context) bool {
	return GetLoginUser(c) != nil
}

// Logout ends the request's session and has the browser drop its cookie.
func Logout(c *gin.Context) error {
	var err error
	if token, cerr := c.Cookie(cookieName); cerr == nil && token != "" {
		err = database.GetDB().Where("token_hash = ?", hash(token)).Delete(&model.Session{}).Error
	}
	setCookie(c, "", -1)
	c.Set(userKey, (*model.User)(nil))
	return err
}

func lookup(c *gin.Context) *model.User {
	token, err := c.Cookie(cookieName)
	if err != nil || token == "" {
		return nil
	}
	user := &model.User{}
	err = database.GetDB().Model(&model.User{}).
		Joins("JOIN sessions ON sessions.user_id = users.id").
		Where("sessions.token_hash = ? AND sessions.expires > ?", hash(token), time.Now().Unix()).
		First(user).Error
	if err != nil {
		if !database.IsNotFound(err) {
			logger.Warning("session: looking up the session:", err)
		}
		return nil
	}
	return user
}

// setCookie writes the session cookie under the panel's base path. It is
// Secure whenever the panel itself serves the request over TLS, as it does
// with its own or an obtained certificate and behind REALITY.
func setCookie(c *gin.Context, value string, maxAge int) {
	path := c.GetString("base_path")
	if path == "" {
		path = "/"
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   c.Request.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
