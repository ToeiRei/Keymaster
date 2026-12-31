// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the hidden background pattern of pale characters that
// ripple when something is chosen.

package stage

import (
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Glyphs is a pattern that is not among [Backdrops], as it has to be found
// first: pale patches of characters that drift, and waves that show the
// characters between them. [Unlocks] tells when it is found, [Wave] sends a
// wave.
const Glyphs = "glyphs"

// Each character has a cell of glyphWidth by glyphHeight; the sheet they are
// taken from has glyphScale pixels for each point. They stand on a line
// glyphBase below its top.
const (
	glyphSet                = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	glyphBase               = 10
	glyphWidth, glyphHeight = 6, 13
	glyphScale              = 2
)

// waveMost is how many waves there are at a time, waveLasts how long one is
// seen and breeze the time between two frames while there is none.
const (
	waveMost  = 4
	waveLasts = 5500 * time.Millisecond
	breeze    = 50 * time.Millisecond
)

// glyphFonts are the plain monospace fonts of macOS, Windows and Linux, where
// they are by default.
func glyphFonts() []string {
	return []string{
		"/System/Library/Fonts/Menlo.ttc",
		filepath.Join(os.Getenv("WINDIR"), "Fonts", "consola.ttf"),
		"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
		"/usr/share/fonts/dejavu-sans-mono-fonts/DejaVuSansMono.ttf",
		"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
		"/usr/share/fonts/liberation-mono-fonts/LiberationMono-Regular.ttf",
	}
}

// glyphFace is the first of the fonts at paths that can be used, or else the
// one Keymaster brings, in the size in which a character is as wide as its
// cell.
func glyphFace(paths []string) font.Face {
	for _, path := range paths {
		if data, err := os.ReadFile(path); err == nil {
			if face := fitted(data); face != nil {
				return face
			}
		}
	}
	return fitted(gomono.TTF)
}

// fitted is the font data in that size, nil if it is none or its characters
// differ in width.
func fitted(data []byte) font.Face {
	fonts, err := opentype.ParseCollection(data)
	if err != nil {
		return nil
	}
	parsed, err := fonts.Font(0)
	if err != nil {
		return nil
	}
	const try, cell = 1000, glyphWidth * glyphScale
	big, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: try, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	narrow, ok := big.GlyphAdvance('i')
	if wide, has := big.GlyphAdvance('M'); !ok || !has || wide != narrow || wide == 0 {
		return nil
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: try * cell * 64 / float64(narrow), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	return face
}

// glyphSheet has the characters beside each other, nil if there is no font.
var glyphSheet = sync.OnceValue(func() *gg.PixelSurface {
	face := glyphFace(glyphFonts())
	if face == nil {
		return nil
	}
	const cell, high = glyphWidth * glyphScale, glyphHeight * glyphScale
	sheet := image.NewNRGBA(image.Rect(0, 0, cell*len(glyphSet), high))
	for i, r := range glyphSet {
		// cut to its cell, so that nothing of it is seen in the next one
		one := image.Rect(i*cell, 0, (i+1)*cell, high)
		if at, mask, from, _, ok := face.Glyph(fixed.P(i*cell, glyphBase*glyphScale), r); ok {
			part := at.Intersect(one)
			draw.DrawMask(sheet, part, image.White, image.Point{}, mask, from.Add(part.Min.Sub(at.Min)), draw.Over)
		}
	}
	surface, err := gg.NewPixelSurface(gg.PixelSurfaceCfg{Width: sheet.Rect.Dx(), Height: sheet.Rect.Dy()})
	if err != nil || surface.Update(sheet.Pix, sheet.Stride) != nil {
		return nil
	}
	return surface
})

// wave starts at a point of the window.
type wave struct {
	x, y float32
	at   time.Time
}

// waves are those of a window. since is when its shaders began to run, which
// is what they count their time from.
type waves struct {
	since time.Time
	all   []wave
}

const waving = "stage.waves"

func wavesOf(w *gg.Window) *waves {
	m := gg.StateMap[string, *waves](w, waving, 1)
	v, ok := m.Get(waving)
	if !ok {
		v = &waves{}
		m.Set(waving, v)
	}
	return v
}

// Wave sends a wave through the pattern [Glyphs] from a point of the window,
// where something was chosen; without that pattern it does nothing.
func Wave(w *gg.Window, x, y float32) {
	if BackdropOf(w) != Glyphs || Reduced(w) || !w.RendersShaders() {
		return
	}
	v := wavesOf(w)
	v.all = append(v.all, wave{x, y, w.Now()})
	v.all = v.all[max(0, len(v.all)-waveMost):]
	w.InvalidateLayout()
}

// WaveFrom is [Wave] from the middle of what l is.
func WaveFrom(w *gg.Window, l *gg.Layout) {
	if l != nil && l.Shape != nil {
		Wave(w, l.Shape.X+l.Shape.Width/2, l.Shape.Y+l.Shape.Height/2)
	}
}

// short is a color in 16 bits, as there is room for few numbers only.
func short(c gg.Color) float32 {
	return float32(int(c.R)>>3<<11 | int(c.G)>>2<<5 | int(c.B)>>3)
}

// glyphs are the characters over an area at the right end of the window; a
// preview has no waves and no quiet place. Where shaders do not run it is
// nil.
func (s *Stage) glyphs(width, height float32, preview bool) gg.View {
	sheet := glyphSheet()
	if !s.W.RendersShaders() || sheet == nil {
		return nil
	}
	v, now := wavesOf(s.W), s.W.Now()
	if v.since.IsZero() {
		v.since = now
	}
	if Reduced(s.W) {
		v.all = nil
	}
	for len(v.all) > 0 && now.Sub(v.all[0].at) > waveLasts {
		v.all = v.all[1:]
	}
	params := make([]float32, 4+3*waveMost)
	params[0], params[1], params[2], params[3] = short(s.Accent), short(s.Muted), width, Move(s.W, Glyphs, 1, Drawn)
	if preview {
		// below zero there is no quiet place
		params[3] *= -1
	}
	ww, wh := s.W.WindowSize()
	for i := range waveMost {
		p := params[4+3*i:]
		p[2] = -1
		if !preview && i < len(v.all) {
			p[0], p[1], p[2] = v.all[i].x-(float32(ww)-width), v.all[i].y-(float32(wh)-height), float32(v.all[i].at.Sub(v.since).Seconds())
		}
	}
	// a wave needs every frame, the breeze does not
	fast := len(v.all) > 0
	if !preview && !Reduced(s.W) {
		s.W.AnimationAdd(&gg.Animate{AnimID: waving, Repeat: true, Delay: breeze, Refresh: gg.AnimationRefreshRenderOnly, Callback: func(_ *gg.Animate, w *gg.Window) {
			if v := wavesOf(w); BackdropOf(w) != Glyphs || Reduced(w) {
				w.AnimationRemove(waving)
			} else if len(v.all) > 0 && w.Now().Sub(v.all[0].at) > waveLasts {
				w.InvalidateLayout()
			}
		}})
	}
	return gg.Row(Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Radius: gg.NoRadius,
		Shader: &gg.Shader{Metal: glyphMetal, MetalDecls: glyphMetalDecls, GLSL: glyphBody, GLSLDecls: glyphDecls, Params: params, Animate: fast, Surface: sheet}}))
}

// It is written once, in GLSL; in Metal the types and the look at the sheet
// have other names, and the inputs are in a struct.
var (
	glyphNames      = strings.NewReplacer("vec2", "float2", "vec3", "float3", "vec4", "float4", "texture(iChannel0, ", "iChannel0.sample(iChannelSampler, ")
	glyphMetalDecls = glyphNames.Replace(glyphDecls)
	glyphMetal      = glyphNames.Replace("vec2 uv = in.uv; vec4 p0 = in.p0; vec4 p1 = in.p1; vec4 p2 = in.p2; vec4 p3 = in.p3;\n" + glyphBody)
)

// glyphDecls has smooth noise, how strong the breeze is at a point of the
// area and how strong a wave is there: a dense rim that runs outwards, with
// threads left behind it that tear.
const glyphDecls = `
float glyphRandom(vec2 p, float seed) {
    vec3 q = fract(vec3(p.x, p.y, p.x + seed) * 0.1031);
    q += dot(q, q.yzx + 33.33);
    return fract((q.x + q.y) * q.z);
}

float glyphNoise(vec2 p) {
    vec2 i = floor(p);
    vec2 f = p - i;
    vec2 u = f * f * (3.0 - 2.0 * f);
    return mix(mix(glyphRandom(i, 3.0), glyphRandom(i + vec2(1.0, 0.0), 3.0), u.x),
        mix(glyphRandom(i + vec2(0.0, 1.0), 3.0), glyphRandom(i + vec2(1.0, 1.0), 3.0), u.x), u.y);
}

float glyphBreeze(vec2 p, float t) {
    vec2 q = vec2(glyphNoise(p / 304.0 + vec2(t * 0.02, 0.0)), glyphNoise(p / 304.0 + vec2(7.3, -t * 0.02)));
    float shape = 0.7 * glyphNoise(p / 136.0 + 1.7 * q - vec2(t * 0.045, t * 0.015))
        + 0.3 * glyphNoise(p / 44.0 + vec2(t * 0.07, -t * 0.05));
    return shape + 0.24 * (glyphNoise(p / 230.0 + vec2(50.0 - t * 0.05, t * 0.07)) - 0.5);
}

float glyphWave(vec2 p, vec3 from, float size, float t, float b) {
    float age = t - from.z;
    if (from.z < 0.0 || age < 0.0) { return 0.0; }
    float life = (age < 1.6 ? 1.0 : exp(-(age - 1.6) * 0.9)) * min(1.0, age * 20.0);
    float grown = max(18.0, size * (1.0 - exp(-age * 2.4)));
    vec2 d = p - from.xy;
    float far = length(d) + 0.001;
    if (life < 0.03 || far > grown * 1.3 + 40.0) { return 0.0; }
    float lobe = glyphNoise(d / far * 1.3 + vec2(fract(from.z * 0.37) * 50.0 + age * 0.12, fract(from.z * 0.73) * 50.0));
    float ragged = glyphNoise(p / 40.0 + vec2(11.1, 3.7));
    float reach = grown * (0.9 + 0.2 * lobe) + 12.0 * (ragged - 0.5) + 40.0 * (b - 0.5);
    float q = far / max(reach, 4.0);
    if (reach <= 4.0 || q > 1.1) { return 0.0; }
    float rim = (q - 0.93) / (0.07 + 0.05 * ragged);
    rim = exp(-rim * rim) * (0.55 + 0.45 * clamp((lobe - 0.2) * 2.0, 0.0, 1.0));
    float inner = 0.0;
    float hollow = min(0.97, age * 0.42);
    float patchy = b > 0.52 ? 1.0 : 0.0;
    if (q < 1.0) {
        if (q > hollow) {
            float k = min(1.0, (q - hollow) / 0.22);
            float tone = glyphNoise(p / vec2(46.0, 30.0) + vec2(21.4, 8.2));
            inner = ((0.3 + 0.42 * q * q) * (0.8 + 0.4 * tone) + 0.14 * patchy) * k * k;
        }
        float least = 0.38 + max(0.0, hollow - q) * 1.5;
        vec2 bent = p + 30.0 * vec2(glyphNoise(p / 90.0 + vec2(4.4, 0.0)), glyphNoise(p / 90.0 + vec2(0.0, 6.6)));
        float one = 1.0 - abs(2.0 * glyphNoise(bent / vec2(58.0, 34.0) + vec2(5.1, 9.3)) - 1.0);
        float two = 1.0 - abs(2.0 * glyphNoise(bent / vec2(36.0, 52.0) + vec2(1.7, 2.9)) - 1.0);
        float strand = max(one * one * one, 0.9 * two * two * two);
        if (strand > least && least < 1.0) {
            inner = max(inner, 0.22 + 0.4 * (strand - least) / (1.0 - least) + 0.08 * patchy);
        }
    }
    return max(rim, inner) * life;
}

vec3 glyphColor(float v) {
    float r = floor(v / 2048.0);
    float g = floor((v - r * 2048.0) / 32.0);
    return vec3(r / 31.0, g / 63.0, (v - r * 2048.0 - g * 32.0) / 31.0);
}
`

// glyphBody picks a character for the cell a pixel is in, which changes now
// and then and more often in a wave. All of a cell is equally strong. At the
// top, where the title is, everything is weaker.
const glyphBody = `
    vec4 frag_color = vec4(0.0);
    vec2 size = iResolution.xy * p0.z / iResolution.x;
    vec2 at = (uv * 0.5 + 0.5) * size;
    vec2 cell = floor(at / vec2(6.0, 13.0));
    vec2 inside = at / vec2(6.0, 13.0) - cell;
    float own = glyphRandom(cell, 7.0);
    float slow = floor(glyphRandom(cell, floor(iTime / 5.5 + own)) * 62.0);
    float fast = floor(glyphRandom(cell, floor(iTime / 0.6 + own) + 0.5) * 62.0);
    float still = texture(iChannel0, vec2((min(slow, 61.0) + inside.x) / 62.0, inside.y)).a;
    float moved = texture(iChannel0, vec2((min(fast, 61.0) + inside.x) / 62.0, inside.y)).a;
    if (max(still, moved) > 0.0) {
        vec2 p = cell * vec2(6.0, 13.0);
        float b = glyphBreeze(p, iTime);
        float most = min(max(size.x, size.y) * 0.45, 420.0);
        float wave = max(max(glyphWave(p, p1.xyz, most, iTime, b), glyphWave(p, vec3(p1.w, p2.xy), most, iTime, b)),
            max(glyphWave(p, vec3(p2.zw, p3.x), most, iTime, b), glyphWave(p, p3.yzw, most, iTime, b)));
        float shown = abs(p0.w);
        if (p0.w > 0.0) { shown *= mix(0.18, 1.0, smoothstep(60.0, 104.0, p.y)); }
        if (wave > 0.16) {
            float level = min(6.0, floor((wave - 0.16) / 0.75 * 7.0));
            frag_color = vec4(glyphColor(p0.x), (0.28 + 0.62 * level / 6.0) * shown * (wave > 0.4 ? moved : still));
        } else if (b > 0.52) {
            float level = min(2.0, floor((b - 0.52) / 0.16 * 3.0));
            frag_color = vec4(glyphColor(p0.y), (0.1 + 0.065 * level) * shown * still);
        }
    }
`
