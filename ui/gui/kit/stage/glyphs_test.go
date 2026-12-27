// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the character sheet and the shader of the pattern of
// characters.

package stage

import (
	"regexp"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/fixed"
)

func TestEachCharacterIsOnTheSheet(t *testing.T) {
	sheet := glyphSheet()
	if sheet == nil {
		t.Fatal("no sheet")
	}
	sheet.ReadPixels(0, func(width, height int, pix []byte, _ uint64) {
		const cell = glyphWidth * glyphScale
		if width != cell*len(glyphSet) || height != glyphHeight*glyphScale {
			t.Fatalf("the sheet is %d by %d", width, height)
		}
		for i, r := range glyphSet {
			var seen int
			for y := range height {
				for x := i * cell; x < (i+1)*cell; x++ {
					if pix[4*(y*width+x)+3] > 128 {
						seen++
					}
				}
			}
			if seen < 10 {
				t.Errorf("%c has %d pixels", r, seen)
			}
		}
	})
}

func TestTheCharactersAreMonospaced(t *testing.T) {
	if fitted(goregular.TTF) != nil || fitted([]byte("none")) != nil {
		t.Error("took a font that is not monospaced")
	}
	for name, paths := range map[string][]string{"system": glyphFonts(), "own": {t.TempDir()}} {
		face := glyphFace(paths)
		if face == nil {
			t.Fatalf("%s: no font", name)
		}
		for _, r := range glyphSet {
			if wide, _ := face.GlyphAdvance(r); (wide - fixed.I(glyphWidth*glyphScale)).Round() != 0 {
				t.Errorf("%s: %c is %v wide", name, r, wide)
			}
		}
	}
}

// A word that only Metal reserves is no error where the shader is written for
// OpenGL, and the pattern would be missing on a Mac.
func TestTheShaderHasNoWordsOfMetal(t *testing.T) {
	if word := regexp.MustCompile(`\b(vec[234]|thread|device|constant|threadgroup|kernel|half|texture\()\b`).FindString(glyphMetalDecls + glyphMetal); word != "" {
		t.Errorf("%q is in the shader", word)
	}
}
