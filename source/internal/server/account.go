package server

import (
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/chza26/familycloud-ha/internal/store"
)

const minPassword = 8

var bcryptCost = bcrypt.DefaultCost // lowered in tests

type person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	a := who(r)
	owners := map[string]bool{}
	s.st.Items(func(i store.Item) bool { owners[i.Owner] = owners[i.Owner] || !i.Trashed(); return false })
	people := []person{}
	for _, u := range s.st.Users() {
		if !u.Deleted || owners[u.ID] {
			people = append(people, person{u.ID, u.Name})
		}
	}
	reply(w, map[string]any{"id": a.user.ID, "name": a.user.Name, "admin": a.admin, "people": people,
		"trashDays": TrashDays, "nasOnline": s.nas.Status().Online})
}

// linkName tells the sign-in page whose personal link was opened.
func (s *Server) linkName(w http.ResponseWriter, r *http.Request) {
	link := r.PathValue("link")
	u, ok := s.st.FindUser(func(u store.User) bool { return u.Link == link })
	if !ok {
		fail(w, http.StatusNotFound, "Dieser Link ist nicht mehr gültig.")
		return
	}
	reply(w, map[string]string{"name": u.Name})
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("x"), bcrypt.DefaultCost)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Password string }
	if !read(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	key := strings.ToLower(name) + "|" + clientIP(r)
	if s.limiter.blocked(key) {
		fail(w, http.StatusTooManyRequests, "Zu viele Versuche. Bitte in 15 Minuten noch einmal probieren.")
		return
	}
	u, ok := s.st.FindUser(func(u store.User) bool { return strings.EqualFold(u.Name, name) })
	hash := dummyHash
	if ok {
		hash = []byte(u.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || !ok {
		s.limiter.add(key)
		fail(w, http.StatusUnauthorized, "Name oder Passwort stimmt nicht.")
		return
	}
	if u.Blocked {
		fail(w, http.StatusForbidden, "Dein Zugang ist gesperrt. Bitte wende dich an den Admin.")
		return
	}
	s.limiter.reset(key)
	token, err := s.st.NewSession(u.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	setCookie(w, token, int(store.SessionTTL.Seconds()))
	reply(w, map[string]string{"name": u.Name})
}

func setCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.st.EndSession(c.Value)
	}
	setCookie(w, "", -1)
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Old, New string }
	if !read(w, r, &in) {
		return
	}
	u := who(r).user
	key := "pw|" + u.ID
	if s.limiter.blocked(key) {
		fail(w, http.StatusTooManyRequests, "Zu viele Versuche. Bitte in 15 Minuten noch einmal probieren.")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Old)) != nil {
		s.limiter.add(key)
		fail(w, http.StatusBadRequest, "Das bisherige Passwort stimmt nicht.")
		return
	}
	hash, msg := hashPassword(in.New)
	if msg != "" {
		fail(w, http.StatusBadRequest, msg)
		return
	}
	if _, err := s.st.UpdateUser(u.ID, func(u *store.User) { u.PasswordHash = hash }); err != nil {
		failErr(w, err)
		return
	}
	if c, err := r.Cookie(cookieName); err == nil {
		s.st.EndSessions(u.ID, c.Value)
	}
	reply(w, map[string]bool{"ok": true})
}

func hashPassword(pw string) (hash, msg string) {
	if len([]rune(pw)) < minPassword {
		return "", "Das Passwort braucht mindestens 8 Zeichen."
	}
	if len(pw) > 72 {
		return "", "Das Passwort ist zu lang (höchstens 72 Zeichen)."
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	if err != nil {
		return "", err.Error()
	}
	return string(h), ""
}
