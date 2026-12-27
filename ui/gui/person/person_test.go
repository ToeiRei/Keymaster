// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the user's name and picture, such as how an image is
// cropped, turned and stored.

package person

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// halves is a picture 40 by 20, red at the left and blue at the right.
func halves() image.Image {
	m := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 20 {
				c = color.RGBA{0, 0, 255, 255}
			}
			m.Set(x, y, c)
		}
	}
	return m
}

func file(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func encoded(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, halves()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAPictureIsMadeSmallAndRound(t *testing.T) {
	data, err := round(file(t, "a.png", encoded(t)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Bounds(); b.Dx() != pictureSide || b.Dy() != pictureSide {
		t.Fatalf("size %v", b)
	}
	if _, _, _, a := m.At(2, 2).RGBA(); a != 0 {
		t.Error("the corner is not cut off")
	}
	left, right := m.At(40, 128), m.At(216, 128)
	if r, _, b, _ := left.RGBA(); r < 0xf000 || b > 0x1000 {
		t.Errorf("left is %v", left)
	}
	if r, _, b, _ := right.RGBA(); b < 0xf000 || r > 0x1000 {
		t.Errorf("right is %v", right)
	}
}

func TestAPictureIsTurnedAsTheCameraWasHeld(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, halves(), nil); err != nil {
		t.Fatal(err)
	}
	// EXIF, big endian, with the orientation 6: turned to the right
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	data := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(exif) + 2)}, exif...)
	data = append(data, b.Bytes()[2:]...)
	if got := orientation(data); got != 6 {
		t.Fatalf("orientation %d", got)
	}
	m := circle(halves(), 6)
	if c := m.NRGBAAt(128, 40); c.R < 0xf0 {
		t.Errorf("top is %v, want what was left", c)
	}
	if c := m.NRGBAAt(128, 216); c.B < 0xf0 {
		t.Errorf("bottom is %v, want what was right", c)
	}
	for n := range data {
		// a broken file is no reason to fail
		orientation(data[:n])
	}
}

func TestWhatIsNoPictureIsRefused(t *testing.T) {
	if _, err := round(file(t, "a.png", []byte("no picture"))); err == nil {
		t.Error("text was taken")
	}
	// the head of a PNG 100000 by 100000
	head := encoded(t)
	copy(head[16:], []byte{0, 1, 0x86, 0xa0, 0, 1, 0x86, 0xa0})
	if _, err := round(file(t, "b.png", head)); err == nil {
		t.Error("a picture too large was taken")
	}
}

func TestTheUserNameIsShownWithoutAFriendlyName(t *testing.T) {
	_, st, saved := fixture(t, "", nil)
	st.user = `OFFICE\vera`
	if st.Name() != st.user || st.Avatar().Name != "vera" {
		t.Errorf("name %q, initials of %q", st.Name(), st.Avatar().Name)
	}
	saved.Name = "Vera"
	if st.Name() != "Vera" || st.User() != `OFFICE\vera` || st.Avatar().Name != "Vera" {
		t.Errorf("name %q, user %q, initials of %q", st.Name(), st.User(), st.Avatar().Name)
	}
}

func TestTheComputerIsBeforeTheUserOnce(t *testing.T) {
	for _, c := range [][3]string{{"vera", "office.example.org", `office\vera`}, {`OFFICE\vera`, "office", `OFFICE\vera`}, {"vera", "", "vera"}, {"", "office", ""}} {
		if got := withHost(c[0], c[1]); got != c[2] {
			t.Errorf("%q on %q is %q", c[0], c[1], got)
		}
	}
}

// fixture is a store in a window, with what it has saved.
func fixture(t *testing.T, dir string, fail error) (*gg.Window, *Store, *Person) {
	t.Helper()
	saved := &Person{}
	st := New(dir, func() Person { return *saved }, func(_ *gg.Window, p Person) error {
		if fail == nil {
			*saved = p
		}
		return fail
	})
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		Use(w, st)
		s := stage.New(w)
		return stage.Column(500, 8, st.NameField(s, 200), st.Pictures(s, 500))
	})
	w.TestRender(nil)
	return w, st, saved
}

func TestAnOwnPictureReplacesTheOneBefore(t *testing.T) {
	dir := t.TempDir()
	w, st, saved := fixture(t, dir, nil)
	st.Take(w, file(t, "a.png", encoded(t)))
	kittest.Pump(t, w, func() bool { return saved.Picture != "" })
	first := saved.Picture
	if !own.MatchString(first) || st.Avatar().Src == "" {
		t.Fatalf("saved %q, shows %+v", first, st.Avatar())
	}
	if again := New(dir, st.get, nil); again.Avatar().Src == "" {
		t.Error("the picture is not there after a start")
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 9, 9))); err != nil {
		t.Fatal(err)
	}
	st.Take(w, file(t, "b.png", b.Bytes()))
	kittest.Pump(t, w, func() bool {
		_, err := os.Stat(filepath.Join(dir, first))
		return saved.Picture != first && errors.Is(err, os.ErrNotExist)
	})
	kittest.Click(t, w, stage.ChoiceID(PictureID, "waves"))
	if saved.Picture != "waves" {
		t.Errorf("saved %q", saved.Picture)
	}
}

func TestOnlyOwnFilesAreRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other.png"), encoded(t), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"other.png", "../other.png", filepath.Join(dir, "other.png")} {
		if st := New(dir, func() Person { return Person{Picture: name} }, nil); st.Avatar().Src != "" {
			t.Errorf("%s was read", name)
		}
	}
}

func TestANameIsSavedTidy(t *testing.T) {
	w, st, saved := fixture(t, "", nil)
	kittest.Type(t, w, NameID, "  Ada   Lovelace ")
	st.Commit(w)
	if saved.Name != "Ada Lovelace" || stage.Initials(st.Name()) != "AL" {
		t.Errorf("saved %q", saved.Name)
	}
	if kittest.Shown(w, OwnID) {
		t.Error("offers a picture without a place for it")
	}
}
