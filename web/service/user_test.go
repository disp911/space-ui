package service

import (
	"testing"
	"time"

	"github.com/disp911/space-ui/v3/database"
	"github.com/disp911/space-ui/v3/database/model"
)

// New credentials end every login of the user, whether they come from the
// panel (UpdateUser) or from the command line (UpdateFirstUser).
func TestNewCredentialsEndEverySession(t *testing.T) {
	listsTestDB(t)
	db := database.GetDB()
	user := &model.User{}
	if err := db.First(user).Error; err != nil {
		t.Fatal(err)
	}
	open := func() {
		t.Helper()
		for _, h := range []string{"a", "b"} {
			if err := db.Create(&model.Session{TokenHash: h, UserId: user.Id, Expires: time.Now().Add(time.Hour).Unix()}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	left := func() int64 {
		var n int64
		db.Model(&model.Session{}).Where("user_id = ?", user.Id).Count(&n)
		return n
	}
	s := UserService{}

	open()
	if err := s.UpdateUser(user.Id, "someone", "new password"); err != nil {
		t.Fatal(err)
	}
	if n := left(); n != 0 {
		t.Fatalf("%d sessions outlive a change in the panel", n)
	}

	open()
	if err := s.UpdateFirstUser("someone else", "another password"); err != nil {
		t.Fatal(err)
	}
	if n := left(); n != 0 {
		t.Fatalf("%d sessions outlive a change from the command line", n)
	}
}
