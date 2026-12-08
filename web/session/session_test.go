package session

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/disp911/space-ui/v3/database"
	"github.com/disp911/space-ui/v3/database/model"
	"github.com/disp911/space-ui/v3/logger"

	"github.com/gin-gonic/gin"
	"github.com/op/go-logging"
)

// request makes a gin context for a request under the base path /secret/,
// carrying the given cookies.
func request(tlsOn bool, cookies ...*http.Cookie) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/secret/panel/api/x", nil)
	if tlsOn {
		c.Request.TLS = &tls.ConnectionState{}
	}
	for _, k := range cookies {
		c.Request.AddCookie(k)
	}
	c.Set("base_path", "/secret/")
	return c, w
}

func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, k := range w.Result().Cookies() {
		if k.Name == cookieName {
			return k
		}
	}
	t.Fatal("no session cookie set")
	return nil
}

func TestCookieIsSecureOverTLSOnly(t *testing.T) {
	for _, tlsOn := range []bool{true, false} {
		c, w := request(tlsOn)
		setCookie(c, "token", 3600)
		k := sessionCookie(t, w)
		if k.Secure != tlsOn {
			t.Errorf("TLS %v: Secure %v", tlsOn, k.Secure)
		}
		if !k.HttpOnly || k.SameSite != http.SameSiteLaxMode || k.Path != "/secret/" || k.MaxAge != 3600 {
			t.Errorf("TLS %v: cookie %+v", tlsOn, k)
		}
	}
}

func testDB(t *testing.T) *model.User {
	t.Helper()
	logger.InitLogger(logging.CRITICAL)
	if err := database.InitDB(filepath.Join(t.TempDir(), "space-ui.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.CloseDB() })
	user := &model.User{}
	if err := database.GetDB().First(user).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func login(t *testing.T, user *model.User, maxAge time.Duration) *http.Cookie {
	t.Helper()
	c, w := request(false)
	if err := Login(c, user, maxAge); err != nil {
		t.Fatal(err)
	}
	return sessionCookie(t, w)
}

func loggedIn(k *http.Cookie) bool {
	c, _ := request(false, k)
	return IsLogin(c)
}

func TestLoginOpensASessionTheDatabaseKnows(t *testing.T) {
	user := testDB(t)
	k := login(t, user, time.Hour)
	c, _ := request(false, k)
	if got := GetLoginUser(c); got == nil || got.Id != user.Id {
		t.Fatalf("user %+v", got)
	}
	var s model.Session
	if err := database.GetDB().First(&s).Error; err != nil {
		t.Fatal(err)
	}
	if s.TokenHash == k.Value || s.TokenHash != hash(k.Value) {
		t.Fatal("the database must hold the token's hash, not the token")
	}
	if again := login(t, user, time.Hour); again.Value == k.Value {
		t.Fatal("a login must get a new token")
	}
}

func TestUnknownAndExpiredSessionsAreRefused(t *testing.T) {
	user := testDB(t)
	if loggedIn(&http.Cookie{Name: cookieName, Value: "made-up"}) {
		t.Fatal("a made-up token passes")
	}
	k := login(t, user, time.Hour)
	if err := database.GetDB().Model(&model.Session{}).Where("1 = 1").Update("expires", time.Now().Unix()-1).Error; err != nil {
		t.Fatal(err)
	}
	if loggedIn(k) {
		t.Fatal("an expired session passes")
	}
	login(t, user, time.Hour) // drops the expired one
	var n int64
	database.GetDB().Model(&model.Session{}).Count(&n)
	if n != 1 {
		t.Fatalf("%d sessions after a login, want the new one only", n)
	}
}

func TestLogoutEndsThatSessionOnly(t *testing.T) {
	user := testDB(t)
	mine, other := login(t, user, time.Hour), login(t, user, time.Hour)
	c, w := request(false, mine)
	if err := Logout(c); err != nil {
		t.Fatal(err)
	}
	if k := sessionCookie(t, w); k.MaxAge >= 0 {
		t.Fatalf("the cookie is not dropped: %+v", k)
	}
	if loggedIn(mine) {
		t.Fatal("a copy of the ended session's cookie still passes")
	}
	if !loggedIn(other) {
		t.Fatal("logout ended another device's session")
	}
}
