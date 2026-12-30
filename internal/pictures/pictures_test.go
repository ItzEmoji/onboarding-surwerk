package pictures

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

var (
	red  = color.RGBA{0xff, 0, 0, 0xff}
	blue = color.RGBA{0, 0, 0xff, 0xff}
)

// twoColours is red on the left and blue on the right.
func twoColours(width, height int) image.Image {
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			picture.Set(x, y, red)
			if x >= width/2 {
				picture.Set(x, y, blue)
			}
		}
	}
	return picture
}

func encode(t *testing.T, picture image.Image, format string) []byte {
	t.Helper()
	var out bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&out, picture)
	case "jpeg":
		err = jpeg.Encode(&out, picture, &jpeg.Options{Quality: 95})
	case "gif":
		err = gif.Encode(&out, picture, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// withExif adds an orientation and a text that stands for the location.
func withExif(file []byte, turn byte) []byte {
	exif := []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00")
	exif = append(exif, turn, 0, 0, 0)
	exif = append(exif, "GPS 47.3769"...)
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(exif)+2)) //nolint:gosec // a few bytes
	return slices.Concat(file[:2], segment, exif, file[2:])
}

func looksLike(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	near := func(a uint32, b uint8) bool { return max(int(a>>8), int(b))-min(int(a>>8), int(b)) < 40 }
	return near(r, want.R) && near(g, want.G) && near(b, want.B)
}

func TestNormalize_CutsASquareAndForgetsTheRest(t *testing.T) {
	wide := twoColours(400, 200)
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}
	for name, c := range map[string]struct {
		file       []byte
		crop       Crop
		start, end color.RGBA // top left and bottom right
	}{
		"PNG, middle":              {encode(t, wide, "png"), Crop{}, red, blue},
		"JPEG, left":               {encode(t, wide, "jpeg"), Crop{100, 0, 0}, red, red},
		"right":                    {encode(t, wide, "png"), Crop{100, 100, 50}, blue, blue},
		"values out of range":      {encode(t, wide, "png"), Crop{9999, -5, 900}, red, red},
		"turned by a phone":        {withExif(encode(t, wide, "jpeg"), 6), Crop{}, red, blue},
		"upside down, left":        {withExif(encode(t, wide, "jpeg"), 3), Crop{100, 0, 0}, blue, blue},
		"transparent":              {encode(t, image.NewNRGBA(image.Rect(0, 0, 10, 10)), "png"), Crop{}, white, white},
		"smaller than the result":  {encode(t, twoColours(2, 2), "png"), Crop{}, red, blue},
		"invalid position of Exif": {withExif(encode(t, wide, "jpeg"), 99), Crop{}, red, blue},
	} {
		out, err := Normalize(c.file, c.crop)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		picture, format, err := image.Decode(bytes.NewReader(out))
		if err != nil || format != "jpeg" || picture.Bounds() != image.Rect(0, 0, Size, Size) {
			t.Fatalf("%s: got %s %v, %v", name, format, picture.Bounds(), err)
		}
		if a, b := picture.At(8, 8), picture.At(Size-9, Size-9); !looksLike(a, c.start) || !looksLike(b, c.end) {
			t.Errorf("%s: got %v and %v", name, a, b)
		}
		if bytes.Contains(out, []byte("GPS")) || bytes.Contains(out, []byte("Exif")) {
			t.Errorf("%s: the location is still in the file", name)
		}
	}
	// Turned by 90 degrees, the left half is at the top.
	out, _ := Normalize(withExif(encode(t, wide, "jpeg"), 6), Crop{})
	picture, _ := jpeg.Decode(bytes.NewReader(out))
	if !looksLike(picture.At(Size-9, 8), red) || !looksLike(picture.At(8, Size-9), blue) {
		t.Error("the picture is not upright")
	}
}

func TestNormalize_RefusesEverythingElse(t *testing.T) {
	// The header of a PNG file that claims to be 50,000 pixels wide.
	huge := encode(t, twoColours(1, 1), "png")
	binary.BigEndian.PutUint32(huge[16:], 50000)
	binary.BigEndian.PutUint32(huge[20:], 50000)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	photo := encode(t, twoColours(100, 100), "jpeg")
	for name, c := range map[string]struct {
		file []byte
		want string
	}{
		"SVG":           {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "PNG or JPEG"},
		"GIF":           {encode(t, twoColours(9, 9), "gif"), "PNG or JPEG"},
		"empty":         {nil, "PNG or JPEG"},
		"cut off":       {photo[:300], "PNG or JPEG"},
		"huge":          {huge, "megapixels"},
		"more than 5MB": {make([]byte, MaxBytes+1), "5 MB"},
	} {
		if _, err := Normalize(c.file, Crop{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

type fixture struct {
	*Service
	t      *testing.T
	ctx    context.Context
	now    time.Time
	user   int64
	asked  []string
	answer func(http.ResponseWriter, *http.Request)
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, ctx: context.Background(), now: time.Date(2027, 1, 11, 7, 0, 0, 0, time.UTC)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r.URL.String())
		f.answer(w, r)
	}))
	t.Cleanup(server.Close)
	f.Service = New(store.NewMemory(), func() time.Time { return f.now })
	f.Client.Transport = server.Client().Transport
	f.answer = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(encode(t, twoColours(80, 80), "png")) }
	f.update(func(tx *store.Tx) error {
		user := model.User{Type: model.AccountLocal, Username: "anna", Name: "Anna", Email: " Anna@Example.com ", Active: true}
		err := tx.Users.Insert(&user)
		f.user = user.ID
		return errors.Join(err, tx.Settings.Insert(&model.Setting{Key: settings.Gravatar, Value: "true"}),
			tx.Settings.Insert(&model.Setting{Key: settings.GravatarURL, Value: server.URL + "/avatar/"}))
	})
	return f
}

func (f *fixture) update(fn func(*store.Tx) error) {
	f.t.Helper()
	if err := f.Store.Update(f.ctx, fn); err != nil {
		f.t.Fatal(err)
	}
}

// refresh runs the background work and returns the address of the picture.
func (f *fixture) refresh() string {
	f.t.Helper()
	if err := f.Refresh(f.ctx); err != nil {
		f.t.Fatal(err)
	}
	return f.url()
}

func (f *fixture) url() (url string) {
	f.update(func(tx *store.Tx) error {
		user, err := tx.Users.Get(f.user)
		url = user.PictureURL()
		return err
	})
	return url
}

func (f *fixture) set(key, value string) {
	f.update(func(tx *store.Tx) error {
		setting, err := store.One(tx.Settings, store.Eq{"name": key})
		setting.Value = value
		return errors.Join(err, tx.Settings.Update(setting))
	})
}

func TestGravatar_IsLoadedInTheBackgroundAndCached(t *testing.T) {
	f := setup(t)
	if err := f.UseGravatar(f.ctx, f.user); err != nil {
		t.Fatal(err)
	}
	if len(f.asked) != 0 || f.url() != "" {
		t.Error("choosing Gravatar already waited for the service")
	}
	select {
	case <-f.Wake():
	default:
		t.Error("the background work was not woken")
	}
	f.refresh()
	if f.refresh() == "" {
		t.Fatal("there is no picture")
	}
	// The hash of "anna@example.com", without spaces and capital letters.
	want := "/avatar/" + Hash("anna@example.com") + "?s=256&d=404"
	if !slices.Equal(f.asked, []string{want}) {
		t.Errorf("asked %v, want only %s", f.asked, want)
	}
	if file, err := f.Load(f.ctx, f.user); err != nil || !bytes.HasPrefix(file, []byte{0xff, 0xd8}) {
		t.Errorf("the stored picture is no JPEG file: %v", err)
	}

	// The service is not reachable: the old picture stays, and nobody asks all the time.
	f.now = f.now.Add(25 * time.Hour)
	f.answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }
	f.refresh()
	if f.refresh() == "" || len(f.asked) != 2 {
		t.Errorf("after an error: picture %q, %d requests", f.url(), len(f.asked))
	}
	f.now = f.now.Add(2 * time.Hour)
	f.answer = http.NotFound
	if got := f.refresh(); got != "" {
		t.Errorf("the service has no picture any more, but %s is shown", got)
	}
}

func TestGravatar_FollowsNoRedirectAndTrustsNoFile(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a redirect was followed") }))
	defer elsewhere.Close()
	for name, answer := range map[string]func(http.ResponseWriter, *http.Request){
		"redirect":  func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, elsewhere.URL, http.StatusFound) },
		"SVG":       func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<svg/>")) },
		"too large": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, MaxBytes+10)) },
	} {
		f := setup(t)
		f.answer = answer
		if err := f.UseGravatar(f.ctx, f.user); err != nil {
			t.Fatal(err)
		}
		if got := f.refresh(); got != "" {
			t.Errorf("%s: got picture %s", name, got)
		}
	}
}

func TestGravatar_NeedsTheAdministratorAndAnAddress(t *testing.T) {
	f := setup(t)
	var problem *Problem
	f.set(settings.Gravatar, "false")
	if err := f.UseGravatar(f.ctx, f.user); !errors.As(err, &problem) {
		t.Errorf("Gravatar is off, but the choice gave %v", err)
	}
	if f.refresh(); len(f.asked) != 0 {
		t.Error("the service was asked although it is off")
	}
	f.set(settings.Gravatar, "true")
	if err := f.UseGravatar(f.ctx, f.user); err != nil {
		t.Fatal(err)
	}
	if f.refresh() == "" {
		t.Fatal("there is no picture")
	}
	f.set(settings.Gravatar, "false")
	if got := f.refresh(); got != "" {
		t.Errorf("Gravatar is off again, but %s is shown", got)
	}
	f.set(settings.Gravatar, "true")
	f.update(func(tx *store.Tx) error {
		user, err := tx.Users.Get(f.user)
		user.Email = ""
		return errors.Join(err, tx.Users.Update(user))
	})
	if err := f.UseGravatar(f.ctx, f.user); !errors.As(err, &problem) {
		t.Errorf("without an email address: got %v", err)
	}
}
