package wordpress

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

// User is the logged-in WordPress user, read from wp_users.
type User struct {
	ID          int64  `db:"ID"`
	Login       string `db:"user_login"`
	Pass        string `db:"user_pass"`
	Email       string `db:"user_email"`
	DisplayName string `db:"display_name"`
	// Token is the session token from the cookie, which nonces include.
	Token string `db:"-"`
}

// Reasons a cookie is refused, named after the WordPress action that fires
// for the same case in wp_validate_auth_cookie.
var (
	ErrNoCookie    = errors.New("no logged-in cookie")
	ErrMalformed   = errors.New("auth_cookie_malformed")
	ErrExpired     = errors.New("auth_cookie_expired")
	ErrBadUsername = errors.New("auth_cookie_bad_username")
	ErrBadHash     = errors.New("auth_cookie_bad_hash")
	ErrBadSession  = errors.New("auth_cookie_bad_session_token")
)

// CookieName is LOGGED_IN_COOKIE: wordpress_logged_in_ and the MD5 of the
// site URL (WP_SITEURL, which overrides the siteurl option), unless
// wp-config.php sets COOKIEHASH or the name itself.
func (s *Site) CookieName(ctx context.Context) (string, error) {
	if name := s.config.Constants["LOGGED_IN_COOKIE"]; name != "" {
		return name, nil
	}
	hash := s.config.Constants["COOKIEHASH"]
	if hash == "" {
		siteurl := strings.TrimRight(s.config.Constants["WP_SITEURL"], "/")
		if siteurl == "" {
			var err error
			if siteurl, err = s.Option(ctx, "siteurl"); err != nil {
				return "", err
			}
		}
		sum := md5.Sum([]byte(siteurl))
		hash = hex.EncodeToString(sum[:])
	}
	return "wordpress_logged_in_" + hash, nil
}

// Option reads a row of wp_options as stored (serialized values stay so).
func (s *Site) Option(ctx context.Context, name string) (string, error) {
	return db.SelectOne[string](ctx, "select option_value from "+s.table("options")+" where option_name = ?", name)
}

// CurrentUser returns the user the request's logged-in cookie names, checked
// the way WordPress's wp_validate_auth_cookie checks it, without PHP.
func (s *Site) CurrentUser(r *web.Request) (*User, error) {
	name, err := s.CookieName(r)
	if err != nil {
		return nil, err
	}
	// Read the raw header: Laravel's EncryptCookies drops every cookie it
	// can't decrypt, which is all of WordPress's. PHP's setcookie
	// percent-encodes the value (| is %7C).
	raw, err := r.Request.Cookie(name)
	if err != nil {
		return nil, ErrNoCookie
	}
	cookie, err := url.QueryUnescape(raw.Value)
	if err != nil || cookie == "" {
		return nil, ErrMalformed
	}
	grace := r.Method == "POST"
	return s.ValidateCookie(r, cookie, grace)
}

// ValidateCookie checks a logged_in cookie value (username|expiration|token|hmac):
// the expiry, the HMAC keyed from LOGGED_IN_KEY, LOGGED_IN_SALT and a
// fragment of the password hash, then the session token in the user's
// session_tokens meta, which logging out deletes. grace allows WordPress's
// extra hour for POST and Ajax requests.
func (s *Site) ValidateCookie(ctx context.Context, cookie string, grace bool) (*User, error) {
	parts := strings.Split(cookie, "|")
	if len(parts) != 4 {
		return nil, ErrMalformed
	}
	username, expiration, token, mac := parts[0], parts[1], parts[2], parts[3]

	expires, _ := strconv.ParseInt(expiration, 10, 64) // PHP's (int) cast reads junk as 0.
	if grace {
		expires += 3600
	}
	if expires < time.Now().Unix() {
		return nil, ErrExpired
	}

	user, err := db.SelectOne[User](ctx, "select ID, user_login, user_pass, user_email, display_name from "+s.table("users")+" where user_login = ?", username)
	var notFound *db.NotFoundError
	if errors.As(err, &notFound) {
		return nil, ErrBadUsername
	}
	if err != nil {
		return nil, err
	}

	var frag string
	if strings.HasPrefix(user.Pass, "$P$") || strings.HasPrefix(user.Pass, "$2y$") {
		frag = substr(user.Pass, 8, 4)
	} else {
		frag = substr(user.Pass, len(user.Pass)-4, 4)
	}
	key := s.hash(username+"|"+frag+"|"+expiration+"|"+token, "LOGGED_IN")
	want := hmacHex(sha256.New, key, username+"|"+expiration+"|"+token)
	if !hmac.Equal([]byte(want), []byte(mac)) {
		return nil, ErrBadHash
	}

	meta, err := db.Select[string](ctx, "select meta_value from "+s.table("usermeta")+" where user_id = ? and meta_key = 'session_tokens' limit 1", user.ID)
	if err != nil {
		return nil, err
	}
	if len(meta) == 0 || !sessionValid(meta[0], token) {
		return nil, ErrBadSession
	}

	user.Token = token
	return &user, nil
}

// sessionValid reports whether the serialized session_tokens array holds the
// token's SHA-256 with an expiration that hasn't passed, as
// WP_User_Meta_Session_Tokens does (old entries are a bare expiration int).
func sessionValid(serialized, token string) bool {
	value, err := Unserialize(serialized)
	if err != nil {
		return false
	}
	sessions, ok := value.(map[string]any)
	if !ok {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	session, ok := sessions[hex.EncodeToString(sum[:])]
	if !ok {
		return false
	}
	var expiration int64
	switch v := session.(type) {
	case int64:
		expiration = v
	case map[string]any:
		expiration, _ = v["expiration"].(int64)
	}
	return expiration >= time.Now().Unix()
}

// Roles reads the user's roles from the serialized <prefix>capabilities
// meta, such as a:1:{s:13:"administrator";b:1;}.
func (s *Site) Roles(ctx context.Context, user *User) ([]string, error) {
	meta, err := db.Select[string](ctx, "select meta_value from "+s.table("usermeta")+" where user_id = ? and meta_key = ? limit 1", user.ID, s.table("capabilities"))
	if err != nil || len(meta) == 0 {
		return nil, err
	}
	value, err := Unserialize(meta[0])
	if err != nil {
		return nil, err
	}
	caps, _ := value.(map[string]any)
	var roles []string
	for role, on := range caps {
		if on == true {
			roles = append(roles, role)
		}
	}
	sort.Strings(roles)
	return roles, nil
}

// Nonce is wp_create_nonce for the user (nil for a guest): ten characters of
// an HMAC over the 12-hour tick, the action, the user ID and the session
// token, so the Go side makes nonces WordPress accepts.
func (s *Site) Nonce(user *User, action string) string {
	return s.nonceAt(user, action, nonceTick())
}

// VerifyNonce is wp_verify_nonce: a nonce from this tick or the one before.
func (s *Site) VerifyNonce(user *User, action, nonce string) bool {
	tick := nonceTick()
	for _, t := range []int64{tick, tick - 1} {
		if nonce != "" && hmac.Equal([]byte(s.nonceAt(user, action, t)), []byte(nonce)) {
			return true
		}
	}
	return false
}

func (s *Site) nonceAt(user *User, action string, tick int64) string {
	var uid int64
	var token string
	if user != nil {
		uid, token = user.ID, user.Token
	}
	h := s.hash(fmt.Sprintf("%d|%s|%d|%s", tick, action, uid, token), "NONCE")
	return h[len(h)-12 : len(h)-2]
}

// nonceTick is ceil(time() / (DAY_IN_SECONDS / 2)), the default nonce_life.
func nonceTick() int64 {
	return (time.Now().Unix() + 43199) / 43200
}

// hash is wp_hash with MD5: an HMAC keyed by wp_salt(scheme), which is the
// scheme's KEY and SALT constants joined.
func (s *Site) hash(data, scheme string) string {
	c := s.config.Constants
	return hmacHex(md5.New, c[scheme+"_KEY"]+c[scheme+"_SALT"], data)
}

func (s *Site) table(name string) string {
	return s.config.TablePrefix + name
}

func hmacHex(h func() hash.Hash, key, data string) string {
	mac := hmac.New(h, []byte(key))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))
}

// substr is PHP's substr for a non-negative start.
func substr(s string, start, length int) string {
	if start < 0 {
		start = 0
	}
	if start >= len(s) {
		return ""
	}
	return s[start:min(start+length, len(s))]
}
