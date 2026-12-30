package app

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// upload sends a file as the profile picture and returns the page.
func (b browser) upload(file []byte, status int) string {
	b.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("picture", "me.png")
	if err != nil {
		b.Fatal(err)
	}
	_, _ = part.Write(file)
	_ = form.Close()
	response, err := b.client.Post(b.base+"/profile/picture", form.FormDataContentType(), &body)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	page, _ := io.ReadAll(response.Body)
	if response.StatusCode != status {
		b.Errorf("the upload answered %d, want %d", response.StatusCode, status)
	}
	return string(page)
}

var pictureAddress = regexp.MustCompile(`/pictures/\d+\?v=[0-9a-f]{16}`)

func TestProfile_OwnPicture(t *testing.T) {
	server := startDemo(t)
	anna := open(t, server, "anna.keller")
	if pictureAddress.MatchString(anna.get("/profile/picture", http.StatusOK, "Your initials are shown")) {
		t.Error("there is a picture before the upload")
	}
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewGray(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	address := pictureAddress.FindString(anna.upload(file.Bytes(), http.StatusOK))
	if address == "" {
		t.Fatal("the page does not show the picture")
	}
	if picture := anna.get(address, http.StatusOK, ""); !strings.HasPrefix(picture, "\xff\xd8") {
		t.Error("the picture is no JPEG file")
	}
	for problem, file := range map[string][]byte{"PNG or JPEG": []byte("<svg/>"), "larger than 5 MB": make([]byte, 6<<20)} {
		if page := anna.upload(file, http.StatusUnprocessableEntity); !strings.Contains(page, problem) {
			t.Errorf("the page does not say %q", problem)
		}
	}

	admin := open(t, server, "admin")
	if list := admin.get("/admin/users", http.StatusOK, "Anna Keller"); !strings.Contains(list, address) {
		t.Error("the user list does not show the picture")
	}
	path := strings.Replace(address[:strings.Index(address, "?")], "/pictures/", "/admin/users/", 1)
	open(t, server, "reto.frei").post(path+"/picture", nil, http.StatusForbidden, "")
	admin.get(path, http.StatusOK, "Remove the picture")
	if page := admin.post(path+"/picture", nil, http.StatusOK, "The picture is removed"); strings.Contains(page, "Remove the picture") {
		t.Error("the picture is still there")
	}
	anna.get(address, http.StatusNotFound, "")
	admin.get("/admin/log?search=picture", http.StatusOK, "Profile picture removed: anna.keller")
	anna.post("/profile/picture/gravatar", nil, http.StatusUnprocessableEntity, "An administrator has to allow Gravatar first")

	stranger, err := http.Get(server.URL + address) //nolint:noctx // a test
	if err != nil {
		t.Fatal(err)
	}
	_ = stranger.Body.Close()
	if stranger.Request.URL.Path != "/login" {
		t.Error("pictures are visible without signing in")
	}
}

func TestProfile_SignsOutTheOtherSessions(t *testing.T) {
	server := startDemo(t)
	here, there, other := open(t, server, "anna.keller"), open(t, server, "anna.keller"), open(t, server, "reto.frei")
	if page := here.get("/profile/security", http.StatusOK, "This session"); strings.Count(page, "Unknown device") != 2 {
		t.Error("the page does not show exactly the two own sessions")
	}
	here.post("/profile/sessions", nil, http.StatusOK, "All other sessions are signed out")
	here.get("/profile/overview", http.StatusOK, "An administrator changes it")
	there.get("/profile/overview", http.StatusOK, "Sign in")
	other.get("/profile/overview", http.StatusOK, "Reto Frei")
}

func TestSettings_GravatarNeedsHTTPS(t *testing.T) {
	server := startDemo(t)
	admin := open(t, server, "admin")
	for _, address := range []string{"http://gravatar.com/avatar/", "https://user@gravatar.com/", "https://gravatar.com/?a=b", "file:///etc", ""} {
		admin.post("/admin/pictures", url.Values{"pictures.gravatar": {"true"}, "pictures.gravatar_url": {address}}, http.StatusUnprocessableEntity, "https://")
	}
	admin.post("/admin/pictures", url.Values{"pictures.gravatar": {"true"}, "pictures.gravatar_url": {"https://seccdn.libravatar.org/avatar/"}}, http.StatusOK, "")
	admin.get("/profile/picture", http.StatusOK, "https://seccdn.libravatar.org/avatar/")
}
