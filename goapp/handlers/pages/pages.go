package pages

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"app/services"
	"app/wordpress"
)

// Show renders a WordPress page with the Go side's layout. WordPress still
// renders the content (blocks, shortcodes, plugins' filters) and Yoast's
// <head> tags; Go checks the login cookie itself and makes the logout nonce.
func Show(r *web.Request) *web.Response {
	// WordPress's permalinks end in a slash and the Go router treats both as
	// one route, so keep WordPress's canonical URL.
	path := wordpress.Untrimmed(r.Request).URL.Path
	if !strings.HasSuffix(path, "/") {
		return web.Redirect(path + "/").WithStatus(http.StatusMovedPermanently)
	}
	site := services.From(r).WordPress
	slug := strings.Trim(path, "/")

	page, err := site.Page(r, r.Request, slug)
	if err != nil {
		return web.Fail(err)
	}
	if page == nil {
		return web.Abort(http.StatusNotFound)
	}

	user, err := site.CurrentUser(r)
	reason := "logged in"
	if err != nil {
		if !isRefusal(err) {
			return web.Fail(err)
		}
		reason = err.Error()
	}

	data := map[string]any{"Page": page, "Login": reason}
	if user != nil {
		roles, err := site.Roles(r, user)
		if err != nil {
			return web.Fail(err)
		}
		data["User"] = user
		data["Roles"] = strings.Join(roles, ", ")
		data["CanEdit"] = slices.ContainsFunc(roles, func(role string) bool { return role == "administrator" || role == "editor" })
		data["EditURL"] = fmt.Sprintf("/wp-admin/post.php?post=%d&action=edit", page.ID)
		data["LogoutURL"] = "/wp-login.php?action=logout&_wpnonce=" + site.Nonce(user, "log-out")
	}
	return web.View("page", data)
}

func isRefusal(err error) bool {
	for _, refusal := range []error{wordpress.ErrNoCookie, wordpress.ErrMalformed, wordpress.ErrExpired, wordpress.ErrBadUsername, wordpress.ErrBadHash, wordpress.ErrBadSession} {
		if errors.Is(err, refusal) {
			return true
		}
	}
	return false
}
