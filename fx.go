package main

import (
	"image/color"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// tint is a color in 0..1 floats, used for text, glow sprites and vector shapes.
type tint struct{ R, G, B float32 }

var (
	colCyan  = tint{0.27, 0.86, 1.00}
	colAmber = tint{1.00, 0.65, 0.20}
	colGold  = tint{1.00, 0.86, 0.18}
	colGreen = tint{0.16, 0.88, 0.49}
	colRed   = tint{0.96, 0.18, 0.26}
	colWhite = tint{0.92, 0.96, 1.00}
	colDim   = tint{0.45, 0.55, 0.68}
)

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// rgba converts the tint to a premultiplied color with the given opacity (0..1).
func (c tint) rgba(a float64) color.RGBA {
	a = clamp01(a)
	return color.RGBA{
		R: uint8(float64(c.R) * a * 255),
		G: uint8(float64(c.G) * a * 255),
		B: uint8(float64(c.B) * a * 255),
		A: uint8(a * 255),
	}
}

// ---------------------------------------------------------------------------
// float64 wrappers around the vector package (keeps drawing code readable)
// ---------------------------------------------------------------------------

func fillRect(dst *ebiten.Image, x, y, w, h float64, c color.RGBA) {
	vector.DrawFilledRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
}

func strokeBox(dst *ebiten.Image, x, y, w, h, width float64, c color.RGBA) {
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), float32(width), c, false)
}

func fillCircle(dst *ebiten.Image, x, y, r float64, c color.RGBA) {
	vector.DrawFilledCircle(dst, float32(x), float32(y), float32(r), c, true)
}

func ringCircle(dst *ebiten.Image, x, y, r, width float64, c color.RGBA) {
	vector.StrokeCircle(dst, float32(x), float32(y), float32(r), float32(width), c, true)
}

// dotLine draws a line as a chain of small dots (no rotation maths, no extra APIs).
func dotLine(dst *ebiten.Image, x0, y0, x1, y1, radius float64, c color.RGBA) {
	n := int(math.Hypot(x1-x0, y1-y0) / 2)
	if n < 1 {
		n = 1
	}
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		fillCircle(dst, x0+(x1-x0)*t, y0+(y1-y0)*t, radius, c)
	}
}

// ---------------------------------------------------------------------------
// sprites (built lazily on the first frame, once the game loop is running)
// ---------------------------------------------------------------------------

const spriteSize = 128

var (
	glowSprite     *ebiten.Image
	vignetteSprite *ebiten.Image
	textCache      = map[string]*ebiten.Image{}
)

func ensureFX() {
	if glowSprite != nil {
		return
	}
	glowSprite = buildGlowSprite()
	vignetteSprite = buildVignetteSprite()
}

// buildGlowSprite makes a white soft radial gradient (premultiplied alpha).
func buildGlowSprite() *ebiten.Image {
	img := ebiten.NewImage(spriteSize, spriteSize)
	pix := make([]byte, spriteSize*spriteSize*4)
	mid := float64(spriteSize-1) / 2
	for y := 0; y < spriteSize; y++ {
		for x := 0; x < spriteSize; x++ {
			d := math.Hypot(float64(x)-mid, float64(y)-mid) / mid
			a := 0.0
			if d < 1 {
				a = math.Pow(1-d, 2.2)
			}
			v := byte(a * 255)
			i := (y*spriteSize + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = v, v, v, v
		}
	}
	img.WritePixels(pix)
	return img
}

// buildVignetteSprite makes a white mask that is transparent in the middle and opaque at the
// edges; tinted black it darkens the corners, tinted red it becomes the danger warning.
func buildVignetteSprite() *ebiten.Image {
	img := ebiten.NewImage(spriteSize, spriteSize)
	pix := make([]byte, spriteSize*spriteSize*4)
	mid := float64(spriteSize-1) / 2
	for y := 0; y < spriteSize; y++ {
		for x := 0; x < spriteSize; x++ {
			dx := (float64(x) - mid) / mid
			dy := (float64(y) - mid) / mid
			d := math.Sqrt(dx*dx+dy*dy) / math.Sqrt2
			a := clamp01((d - 0.35) / 0.65)
			a = a * a
			v := byte(a * 255)
			i := (y*spriteSize + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = v, v, v, v
		}
	}
	img.WritePixels(pix)
	return img
}

// drawGlow adds a soft light blob (additive blending) centred on x, y.
func drawGlow(dst *ebiten.Image, x, y, radius float64, c tint, a float32) {
	if glowSprite == nil || radius <= 0 || a <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	s := radius * 2 / spriteSize
	op.GeoM.Scale(s, s)
	op.GeoM.Translate(x-radius, y-radius)
	op.ColorScale.Scale(c.R*a, c.G*a, c.B*a, a)
	op.Blend = ebiten.BlendLighter
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(glowSprite, op)
}

// drawVignette stretches the edge mask over a rectangle.
func drawVignette(dst *ebiten.Image, x, y, w, h float64, c tint, a float32) {
	if vignetteSprite == nil || a <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(w/spriteSize, h/spriteSize)
	op.GeoM.Translate(x, y)
	op.ColorScale.Scale(c.R*a, c.G*a, c.B*a, a)
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(vignetteSprite, op)
}

// ---------------------------------------------------------------------------
// text: Ebitengine's built-in 6x16 pixel font, rendered once and scaled/tinted
// ---------------------------------------------------------------------------

const (
	glyphW = 6
	glyphH = 16
)

func textWidth(s string, scale float64) float64 {
	return float64(len(s)) * glyphW * scale
}

func textImage(s string) *ebiten.Image {
	if img, ok := textCache[s]; ok {
		return img
	}
	if len(textCache) > 500 {
		textCache = map[string]*ebiten.Image{}
	}
	w := len(s) * glyphW
	if w < 1 {
		w = 1
	}
	img := ebiten.NewImage(w, glyphH)
	ebitenutil.DebugPrint(img, s)
	textCache[s] = img
	return img
}

// drawText draws ASCII text with its top-left corner at x, y. Use whole-number scales for crisp pixels.
func drawText(dst *ebiten.Image, s string, x, y, scale float64, c tint, a float32) {
	if s == "" || a <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(x, y)
	op.ColorScale.Scale(c.R*a, c.G*a, c.B*a, a)
	if scale == math.Floor(scale) {
		op.Filter = ebiten.FilterNearest
	} else {
		op.Filter = ebiten.FilterLinear
	}
	dst.DrawImage(textImage(s), op)
}

func drawTextCentered(dst *ebiten.Image, s string, cx, y, scale float64, c tint, a float32) {
	drawText(dst, s, cx-textWidth(s, scale)/2, y, scale, c, a)
}

// drawGlowText draws a title with a soft halo behind it.
func drawGlowText(dst *ebiten.Image, s string, cx, y, scale float64, c tint) {
	w := textWidth(s, scale)
	drawGlow(dst, cx, y+glyphH*scale/2, w*0.62, c, 0.28)
	drawTextCentered(dst, s, cx, y, scale, c, 1)
}

// ---------------------------------------------------------------------------
// panels and stars
// ---------------------------------------------------------------------------

func drawPanel(dst *ebiten.Image, x, y, w, h float64, fill color.RGBA, accent tint) {
	fillRect(dst, x, y, w, h, fill)
	strokeBox(dst, x, y, w, h, 1, accent.rgba(0.45))
	// bright corner brackets
	const arm = 10.0
	c := accent.rgba(0.95)
	fillRect(dst, x, y, arm, 2, c)
	fillRect(dst, x, y, 2, arm, c)
	fillRect(dst, x+w-arm, y, arm, 2, c)
	fillRect(dst, x+w-2, y, 2, arm, c)
	fillRect(dst, x, y+h-2, arm, 2, c)
	fillRect(dst, x, y+h-arm, 2, arm, c)
	fillRect(dst, x+w-arm, y+h-2, arm, 2, c)
	fillRect(dst, x+w-2, y+h-arm, 2, arm, c)
}

// drawStar draws a five-pointed star outline (pentagram), glowing when filled.
func drawStar(dst *ebiten.Image, cx, cy, r float64, filled bool, c tint, a float64) {
	var px, py [5]float64
	for i := 0; i < 5; i++ {
		ang := -math.Pi/2 + float64(i)*2*math.Pi/5
		px[i] = cx + math.Cos(ang)*r
		py[i] = cy + math.Sin(ang)*r
	}
	col := c.rgba(a)
	if filled {
		drawGlow(dst, cx, cy, r*3, c, float32(0.5*a))
	} else {
		col = colDim.rgba(0.45 * a)
	}
	for i := 0; i < 5; i++ {
		j := (i + 2) % 5
		dotLine(dst, px[i], py[i], px[j], py[j], 1.1, col)
	}
	if filled {
		fillCircle(dst, cx, cy, r*0.4, c.rgba(a))
	}
}

// ---------------------------------------------------------------------------
// particles and screen shake
// ---------------------------------------------------------------------------

type Particle struct {
	X, Y, VX, VY float64
	Life         int
	MaxLife      int
	Size         float64
	Col          tint
}

const maxParticles = 600

func (g *Game) burst(x, y float64, n int, speed float64, c tint, size float64) {
	for i := 0; i < n && len(g.particles) < maxParticles; i++ {
		ang := rand.Float64() * 2 * math.Pi
		v := speed * (0.35 + 0.65*rand.Float64())
		life := 24 + rand.Intn(26)
		g.particles = append(g.particles, Particle{
			X: x, Y: y, VX: math.Cos(ang) * v, VY: math.Sin(ang) * v,
			Life: life, MaxLife: life, Size: size, Col: c,
		})
	}
}

func (g *Game) updateParticles() {
	alive := g.particles[:0]
	for _, p := range g.particles {
		p.X += p.VX
		p.Y += p.VY
		p.VX *= 0.95
		p.VY *= 0.95
		p.Life--
		if p.Life > 0 {
			alive = append(alive, p)
		}
	}
	g.particles = alive
}

func (g *Game) addShake(amount float64) {
	if amount > g.shake {
		g.shake = amount
	}
}

func (g *Game) updateFX() {
	g.updateParticles()
	g.shake *= 0.88
	if g.shake < 0.2 {
		g.shake = 0
	}
	g.beat = math.Max(0, g.beat-0.05)
	if g.screen == ScreenWon {
		g.winTicks++
	} else {
		g.winTicks = 0
	}
}
