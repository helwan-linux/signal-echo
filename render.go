package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
)

var colBlack = tint{0, 0, 0}

var colPanel = color.RGBA{8, 15, 28, 245}

func formatTicks(t int) string {
	s := t / 60
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func (g *Game) Draw(screen *ebiten.Image) {
	ensureFX()
	screen.Fill(color.RGBA{4, 7, 14, 255})

	switch g.screen {
	case ScreenMenu, ScreenSettings:
		g.drawMenu(screen)
	case ScreenLevelSelect:
		g.drawLevelSelect(screen)
	case ScreenAchievements:
		g.drawAchievements(screen)
	case ScreenHelp:
		g.drawHelp(screen)
	case ScreenAbout:
		g.drawAbout(screen)
	default:
		g.drawGame(screen)
	}
	g.drawToast(screen)
}

// ---------------------------------------------------------------------------
// gameplay
// ---------------------------------------------------------------------------

func (g *Game) drawGame(screen *ebiten.Image) {
	if g.canvas == nil {
		g.canvas = ebiten.NewImage(screenW, worldH)
	}
	g.drawWorld(g.canvas)

	op := &ebiten.DrawImageOptions{}
	if g.shakeOn && g.shake > 0 {
		op.GeoM.Translate((rand.Float64()*2-1)*g.shake, (rand.Float64()*2-1)*g.shake)
	}
	screen.DrawImage(g.canvas, op)

	drawVignette(screen, 0, 0, screenW, worldH, colBlack, 0.6)
	if g.danger > 0.02 {
		drawVignette(screen, 0, 0, screenW, worldH, colRed, float32(g.danger*(0.5+0.4*g.beat)))
	}

	lvl := Levels[g.levelIdx]
	if g.showHints && g.pulsesUsed == 0 && lvl.Hint != "" && g.screen == ScreenPlaying {
		w := textWidth("TIP: "+lvl.Hint, 1) + 24
		drawPanel(screen, (float64(screenW)-w)/2, 10, w, 28, color.RGBA{4, 10, 20, 215}, colCyan)
		drawTextCentered(screen, "TIP: "+lvl.Hint, float64(screenW)/2, 16, 1, colWhite, 1)
	}

	g.drawHUD(screen)
	if g.screen != ScreenPlaying {
		g.drawOverlay(screen)
	}
}

func (g *Game) drawDotGrid(dst *ebiten.Image) {
	for r := 0; r < gridSize; r++ {
		for c := 0; c < gridSize; c++ {
			cx := float64(c*tileSize + tileSize/2)
			cy := float64(r*tileSize + tileSize/2)
			a := 0.07
			for _, p := range g.pulses {
				if p.IsNoise {
					continue
				}
				d := math.Abs(math.Hypot(cx-p.X, cy-p.Y) - p.Radius)
				if d < 22 {
					a += (1 - d/22) * 0.5 * p.Alpha
				}
			}
			fillRect(dst, cx-1, cy-1, 2, 2, colCyan.rgba(math.Min(a, 0.8)))
		}
	}
}

func (g *Game) drawWorld(dst *ebiten.Image) {
	dst.Fill(color.RGBA{4, 7, 14, 255})
	g.drawDotGrid(dst)

	// walls and doors that a pulse has lit up
	for r := 0; r < gridSize; r++ {
		for c := 0; c < gridSize; c++ {
			a := g.wallAlpha[r][c]
			if a <= 0.01 {
				continue
			}
			cell := g.grid[r][c]
			if cell != cellWall && cell != cellDoor {
				continue
			}
			col := colCyan
			if cell == cellDoor {
				col = colAmber
			}
			x, y := float64(c*tileSize), float64(r*tileSize)
			fillRect(dst, x+1, y+1, tileSize-2, tileSize-2, col.rgba(a*0.38))
			strokeBox(dst, x+1.5, y+1.5, tileSize-3, tileSize-3, 1.5, col.rgba(a*1.4))
			if a > 0.2 {
				drawGlow(dst, x+tileSize/2, y+tileSize/2, 38, col, float32(a*0.35))
			}
		}
	}

	// key
	if !g.hasKey && g.keyAlpha > 0 {
		a := g.keyAlpha
		drawGlow(dst, g.keyX, g.keyY, 30, colGold, float32(a*0.7))
		fillCircle(dst, g.keyX, g.keyY, 6, colGold.rgba(a))
		ringCircle(dst, g.keyX, g.keyY, 10+2*math.Sin(float64(g.ticks)*0.15), 1.5, colGold.rgba(a*0.8))
	}

	// exit (always visible once you hold the key)
	if g.exitAlpha > 0 || g.hasKey {
		a := math.Max(g.exitAlpha, 0.45*boolFloat(g.hasKey))
		beat := 0.5 + 0.5*math.Sin(float64(g.ticks)*0.1)
		drawGlow(dst, g.exitX, g.exitY, 34+6*beat, colGreen, float32(a*0.8))
		fillRect(dst, g.exitX-10, g.exitY-10, 20, 20, colGreen.rgba(a))
		strokeBox(dst, g.exitX-14, g.exitY-14, 28, 28, 1.5, colGreen.rgba(a*(0.6+0.4*beat)))
	}

	// hunters (only while revealed) and their alert rings
	for _, e := range g.enemies {
		if e.Alpha > 0 {
			drawGlow(dst, e.X, e.Y, 34, colRed, float32(e.Alpha*0.8))
			fillCircle(dst, e.X, e.Y, 10, colRed.rgba(e.Alpha))
			fillCircle(dst, e.X, e.Y, 3.5, colWhite.rgba(e.Alpha))
		}
		if e.AlertTimer > 0 {
			t := float64(e.AlertTimer) / 50.0
			ringCircle(dst, e.X, e.Y, 16+(1-t)*14, 2, colRed.rgba(t*0.8))
		}
	}

	// sound waves
	for _, p := range g.pulses {
		c := colCyan
		w := 3.0
		if p.IsDecoy {
			c = colAmber
		} else if p.IsNoise {
			c = colDim
			w = 2
		}
		if !p.IsNoise {
			drawGlow(dst, p.X, p.Y, p.Radius, c, float32(0.10*p.Alpha))
		}
		ringCircle(dst, p.X, p.Y, p.Radius, w, c.rgba(p.Alpha*0.85))
		if !p.IsNoise {
			ringCircle(dst, p.X, p.Y, p.Radius*0.93, 1.5, c.rgba(p.Alpha*0.4))
		}
	}

	for _, p := range g.particles {
		t := float64(p.Life) / float64(p.MaxLife)
		fillCircle(dst, p.X, p.Y, p.Size*(0.4+0.6*t), p.Col.rgba(t))
	}

	// player
	if g.screen != ScreenGameOver {
		drawGlow(dst, g.playerX, g.playerY, 38, colWhite, 0.30)
		fillCircle(dst, g.playerX, g.playerY, 8, color.RGBA{245, 250, 255, 255})
		fillCircle(dst, g.playerX+g.facingX*12, g.playerY+g.facingY*12, 2.5, colCyan.rgba(0.9))
	}
}

func (g *Game) drawHUD(screen *ebiten.Image) {
	lvl := Levels[g.levelIdx]
	y := float64(worldH)
	fillRect(screen, 0, y, screenW, hudHeight, color.RGBA{9, 14, 26, 255})
	fillRect(screen, 0, y, screenW, 2, colCyan.rgba(0.6))

	drawText(screen, lvl.Name, 14, y+8, 1, colCyan, 1)
	drawText(screen, "ESC PAUSE   R RETRY", float64(screenW)-122, y+8, 1, colDim, 0.8)

	// key
	if g.hasKey {
		drawGlow(screen, 24, y+46, 18, colGold, 0.7)
		fillCircle(screen, 24, y+46, 6, colGold.rgba(1))
		drawText(screen, "KEY", 38, y+38, 1, colGold, 1)
	} else {
		ringCircle(screen, 24, y+46, 6, 1.5, colDim.rgba(0.8))
		drawText(screen, "KEY", 38, y+38, 1, colDim, 1)
	}

	// decoys
	drawText(screen, "DECOYS", 96, y+28, 1, colDim, 1)
	for i := 0; i < lvl.MaxDecoys; i++ {
		x := 100 + float64(i)*16
		if i < g.decoysLeft {
			fillCircle(screen, x, y+54, 5, colAmber.rgba(1))
		} else {
			ringCircle(screen, x, y+54, 5, 1.2, colDim.rgba(0.5))
		}
	}

	// echoes vs par
	echoCol := colGreen
	if g.pulsesUsed > lvl.ParEchoes {
		echoCol = colAmber
	}
	if g.pulsesUsed > lvl.ParEchoes+2 {
		echoCol = colRed
	}
	drawText(screen, fmt.Sprintf("ECHOES %d / PAR %d", g.pulsesUsed, lvl.ParEchoes), 190, y+28, 1, echoCol, 1)
	for i := 0; i < lvl.ParEchoes+2; i++ {
		x := 190 + float64(i)*14
		col := colDim.rgba(0.35)
		if i < g.pulsesUsed {
			col = echoCol.rgba(0.95)
		}
		fillRect(screen, x, y+50, 10, 6, col)
	}

	// time
	drawText(screen, "TIME", 396, y+24, 1, colDim, 1)
	drawText(screen, formatTicks(g.levelTicks), 396, y+40, 2, colWhite, 1)

	// rating you are currently on track for
	drawText(screen, "RATING", 520, y+24, 1, colDim, 1)
	potential := starRating(g.pulsesUsed, lvl.ParEchoes)
	for i := 0; i < 3; i++ {
		drawStar(screen, 536+float64(i)*34, y+54, 10, i < potential, colGold, 1)
	}
}

func (g *Game) drawOverlay(screen *ebiten.Image) {
	fillRect(screen, 0, 0, screenW, worldH, color.RGBA{0, 0, 0, 150})
	cx := float64(screenW) / 2

	switch g.screen {
	case ScreenPaused:
		drawPanel(screen, cx-210, 190, 420, 280, colPanel, colCyan)
		drawGlowText(screen, "PAUSED", cx, 214, 4, colCyan)
		drawText(screen, "ENTER / ESC    RESUME", cx-110, 300, 1, colWhite, 1)
		drawText(screen, "R              RESTART SECTOR", cx-110, 326, 1, colWhite, 1)
		drawText(screen, "M              MAIN MENU", cx-110, 352, 1, colWhite, 1)
		drawTextCentered(screen, "WASD MOVE   SPACE ECHO   Q DECOY   SHIFT SPRINT", cx, 410, 1, colDim, 1)

	case ScreenGameOver:
		drawPanel(screen, cx-220, 190, 440, 260, colPanel, colRed)
		drawGlowText(screen, "SIGNAL LOST", cx, 214, 4, colRed)
		drawTextCentered(screen, "A hunter heard you. Listen for the heartbeat.", cx, 300, 1, colWhite, 1)
		drawTextCentered(screen, "Decoys pull hunters away. Sprinting is loud.", cx, 324, 1, colDim, 1)
		drawTextCentered(screen, "ENTER: RETRY       ESC: MAIN MENU", cx, 390, 1, colWhite, 1)

	case ScreenWon:
		lvl := Levels[g.levelIdx]
		drawPanel(screen, cx-220, 140, 440, 380, colPanel, colGreen)
		drawGlowText(screen, "SECTOR CLEAR", cx, 162, 4, colGreen)
		for i := 0; i < 3; i++ {
			sx := cx + float64(i-1)*86
			start := 12 + i*14
			if i < g.lastStars && g.winTicks > start {
				pop := clamp01(float64(g.winTicks-start) / 10)
				drawStar(screen, sx, 270, 26*(0.6+0.4*pop), true, colGold, pop)
			} else {
				drawStar(screen, sx, 270, 26, false, colGold, 1)
			}
		}
		drawTextCentered(screen, fmt.Sprintf("ECHOES %d (PAR %d)     TIME %s", g.pulsesUsed, lvl.ParEchoes, formatTicks(g.levelTicks)),
			cx, 330, 1, colWhite, 1)
		if g.newBest {
			blink := float32(0.65 + 0.35*math.Sin(float64(g.ticks)*0.2))
			drawTextCentered(screen, "NEW BEST!", cx, 358, 2, colGold, blink)
		}
		drawTextCentered(screen, fmt.Sprintf("TOTAL STARS %d / %d", g.achievements.TotalStars(), len(Levels)*3),
			cx, 402, 1, colDim, 1)
		next := "ENTER: NEXT SECTOR"
		if g.levelIdx+1 >= len(Levels) {
			next = "ENTER: FINISH"
		}
		drawTextCentered(screen, next+"      ESC: MAIN MENU", cx, 450, 1, colWhite, 1)

	case ScreenComplete:
		drawPanel(screen, cx-230, 170, 460, 300, colPanel, colGold)
		drawGlowText(screen, "ALL SIGNALS FOUND", cx, 196, 3, colGold)
		drawTextCentered(screen, "You escaped every sector.", cx, 270, 1, colWhite, 1)
		drawTextCentered(screen, fmt.Sprintf("STARS %d / %d     ESCAPES %d", g.achievements.TotalStars(),
			len(Levels)*3, g.achievements.TotalEscapes), cx, 300, 1, colGold, 1)
		drawTextCentered(screen, "Replay sectors to earn the missing stars.", cx, 330, 1, colDim, 1)
		drawTextCentered(screen, "ENTER: PLAY AGAIN      ESC: MAIN MENU", cx, 400, 1, colWhite, 1)
	}
}

func (g *Game) drawToast(screen *ebiten.Image) {
	t := g.achievements.ActiveToast
	if t == nil {
		return
	}
	left := g.achievements.toastTimer
	slide := clamp01(float64(210-left) / 12)
	fade := clamp01(float64(left) / 20)
	y := 14 - (1-slide)*70
	drawPanel(screen, 120, y, 420, 56, color.RGBA{6, 40, 52, 248}, colGold)
	drawText(screen, "ACHIEVEMENT UNLOCKED", 138, y+10, 1, colGold, float32(fade))
	drawText(screen, t.Title+" - "+t.Description, 138, y+30, 1, colWhite, float32(fade))
}

// ---------------------------------------------------------------------------
// menus
// ---------------------------------------------------------------------------

func (g *Game) drawMenu(screen *ebiten.Image) {
	cx := float64(screenW) / 2
	cy := 160.0

	// drifting blips in the dark
	for i := 0; i < 16; i++ {
		bx := math.Mod(float64(i*131)+float64(g.ticks)*0.12*float64(1+i%3), float64(screenW))
		by := float64((i * 71) % screenH)
		a := 0.12 + 0.12*math.Sin(float64(g.ticks)*0.03+float64(i))
		fillCircle(screen, bx, by, 1.6, colCyan.rgba(a))
	}
	// sonar rings expanding from behind the title
	for k := 0; k < 6; k++ {
		phase := math.Mod(float64(g.ticks)*1.1+float64(k)*60, 360)
		ringCircle(screen, cx, cy, 20+phase, 2, colCyan.rgba((1-phase/360)*0.45))
	}
	drawGlow(screen, cx, cy, 130, colCyan, 0.22)

	drawGlowText(screen, "SIGNAL ECHO", cx, 120, 5, colCyan)
	drawTextCentered(screen, "HEAR  /  SURVIVE  /  ESCAPE", cx, 212, 2, colDim, 1)

	if g.screen == ScreenSettings {
		g.drawSettingsPanel(screen, cx)
		return
	}

	items := []string{
		"PLAY / SELECT SECTOR",
		fmt.Sprintf("ACHIEVEMENTS (%d/%d)", g.achievements.UnlockedCount(), len(g.achievements.Items)),
		"HELP & CONTROLS",
		"SETTINGS",
		"ABOUT",
		"QUIT",
	}
	for i, item := range items {
		y := 285 + float64(i)*52
		if i == g.menuIndex {
			drawPanel(screen, cx-190, y-8, 380, 48, color.RGBA{8, 36, 62, 235}, colCyan)
			drawGlow(screen, cx, y+16, 160, colCyan, 0.10)
			drawTextCentered(screen, item, cx, y, 2, colWhite, 1)
		} else {
			drawTextCentered(screen, item, cx, y, 2, colDim, 1)
		}
	}
	drawTextCentered(screen, "UP / DOWN: SELECT        ENTER: CONFIRM", cx, 650, 1, colDim, 1)
	drawText(screen, appVersion, float64(screenW)-50, float64(screenH)-24, 1, colDim, 0.6)
}

func onOff(v bool) string {
	if v {
		return "ON"
	}
	return "OFF"
}

func (g *Game) drawSettingsPanel(screen *ebiten.Image, cx float64) {
	drawPanel(screen, cx-250, 275, 500, 340, colPanel, colCyan)
	drawTextCentered(screen, "SETTINGS", cx, 295, 3, colCyan, 1)
	x := cx - 215
	drawText(screen, "Sound Effects & Music: "+onOff(!g.muted)+"    (M)", x, 360, 1, colWhite, 1)
	drawText(screen, "Level Tips:             "+onOff(g.showHints)+"    (H)", x, 392, 1, colWhite, 1)
	drawText(screen, "Screen Shake:           "+onOff(g.shakeOn)+"    (V)", x, 424, 1, colWhite, 1)
	drawText(screen, "F10 mute anywhere   |   F11 fullscreen", x, 456, 1, colDim, 1)
	if g.resetConfirmTimer > 0 {
		drawText(screen, "PRESS BACKSPACE AGAIN TO CONFIRM RESET!", x, 500, 1, colRed, 1)
	} else {
		drawText(screen, "BACKSPACE: reset progress, stars & achievements", x, 500, 1, colDim, 1)
	}
	drawTextCentered(screen, "ENTER or ESC: back", cx, 570, 1, colWhite, 1)
}

func (g *Game) drawLevelSelect(screen *ebiten.Image) {
	cx := float64(screenW) / 2
	drawPanel(screen, 40, 24, screenW-80, screenH-48, colPanel, colCyan)
	drawTextCentered(screen, "SELECT SECTOR", cx, 42, 2, colCyan, 1)
	drawTextCentered(screen, fmt.Sprintf("SECTOR %d/%d   |   UNLOCKED %d   |   STARS %d/%d",
		g.levelSelectIndex+1, len(Levels), g.achievements.MaxUnlockedLevel+1,
		g.achievements.TotalStars(), len(Levels)*3), cx, 78, 1, colDim, 1)

	const visibleRows = 7
	const rowH = 70.0
	const gap = 8.0
	const top = 108.0
	startIdx := 0
	if g.levelSelectIndex >= visibleRows {
		startIdx = g.levelSelectIndex - visibleRows + 1
	}
	if startIdx+visibleRows > len(Levels) {
		startIdx = maxInt(0, len(Levels)-visibleRows)
	}

	for row := 0; row < visibleRows && startIdx+row < len(Levels); row++ {
		i := startIdx + row
		lvl := Levels[i]
		y := top + float64(row)*(rowH+gap)
		unlocked := i <= g.achievements.MaxUnlockedLevel
		selected := i == g.levelSelectIndex

		fill := color.RGBA{12, 20, 34, 220}
		accent := colDim
		if selected {
			fill = color.RGBA{10, 50, 82, 245}
			accent = colCyan
		}
		drawPanel(screen, 64, y, screenW-140, rowH, fill, accent)

		if unlocked {
			nameCol := colWhite
			if selected {
				nameCol = colCyan
			}
			drawText(screen, lvl.Name, 82, y+8, 1, nameCol, 1)
			drawText(screen, fmt.Sprintf("Hunters %d   Decoys %d   Par %d echoes",
				len(lvl.Enemies), lvl.MaxDecoys, lvl.ParEchoes), 82, y+26, 1, colDim, 1)
			drawText(screen, elideText(lvl.Hint, 56), 82, y+44, 1, colDim, 0.8)
			got := g.achievements.StarsFor(i)
			for s := 0; s < 3; s++ {
				drawStar(screen, float64(screenW)-150+float64(s)*30, y+rowH/2, 9, s < got, colGold, 1)
			}
		} else {
			drawText(screen, fmt.Sprintf("%02d // LOCKED SECTOR", i+1), 82, y+8, 1, colDim, 0.7)
			drawText(screen, "Clear the previous sector to unlock.", 82, y+30, 1, colDim, 0.6)
		}
	}

	// scrollbar
	trackH := float64(visibleRows) * (rowH + gap)
	thumbH := trackH * float64(visibleRows) / float64(len(Levels))
	thumbY := top + (trackH-thumbH)*float64(startIdx)/float64(maxInt(1, len(Levels)-visibleRows))
	fillRect(screen, float64(screenW)-58, top, 3, trackH, colDim.rgba(0.2))
	fillRect(screen, float64(screenW)-58, thumbY, 3, thumbH, colCyan.rgba(0.8))

	drawTextCentered(screen, "ENTER: START    PGUP/PGDN: JUMP 7    ESC: BACK", cx, float64(screenH)-52, 1, colDim, 1)
}

// elideText shortens long hints so they fit on one row.
func elideText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func (g *Game) drawHelp(screen *ebiten.Image) {
	cx := float64(screenW) / 2
	drawPanel(screen, 40, 24, screenW-80, screenH-48, colPanel, colCyan)
	drawTextCentered(screen, "HELP & FIELD MANUAL", cx, 40, 2, colCyan, 1)

	lines := []string{
		"#GOAL   (90 sectors, each on a 15x15 grid)",
		"Find the yellow KEY, open the amber GATE, reach the green EXIT.",
		"You can't see. The hunters can't see. Everyone listens.",
		"#YOUR TOOLS",
		"SPACE  Echo pulse: lights up walls, key, exit and hunters for a moment,",
		"       but every hunter in earshot comes to investigate.",
		"Q      Decoy: throws a sound ahead of you to lure hunters away.",
		"       It only shows hunters; it does not map the level.",
		"SHIFT  Sprint: faster, but your footsteps make noise. Walking is silent.",
		"BUMP   Touching a wall softly lights up that tile.",
		"#THE HUNTERS",
		"They hunt by sound only, and walk around walls to reach it.",
		"From sector 6 on they also pace slowly around their post.",
		"A heartbeat and a red screen edge mean a hunter is close. Back off quietly.",
		"#STARS",
		"3 stars: at or under PAR echoes.   2 stars: PAR + 2.   1 star: more.",
		"Replay a sector any time to improve its rating.",
		"#CONTROLS",
		"WASD / Arrows move  |  R retry  |  ESC pause  |  F10 mute  |  F11 fullscreen",
	}
	y := 84.0
	for _, line := range lines {
		if line[0] == '#' {
			y += 8
			drawText(screen, line[1:], 66, y, 1, colGold, 1)
			y += 22
			continue
		}
		drawText(screen, line, 66, y, 1, colWhite, 1)
		y += 20
	}
	drawTextCentered(screen, "PRESS ENTER OR ESC TO RETURN", cx, float64(screenH)-60, 1, colDim, 1)
}

func (g *Game) drawAbout(screen *ebiten.Image) {
	cx := float64(screenW) / 2
	drawPanel(screen, 40, 60, screenW-80, screenH-120, colPanel, colCyan)
	drawGlowText(screen, "SIGNAL ECHO", cx, 90, 3, colCyan)
	lines := []string{
		"Version:  " + appVersion,
		"Genre:    2D acoustic stealth puzzle",
		"Engine:   Go + Ebitengine v2",
		"Art/Sound: 100% procedural, no external assets",
		"",
		"Every pulse of light is also a sound.",
		"Balance seeing the maze against staying unheard.",
		"",
		"Save data:",
		"  " + g.achievements.savePath,
	}
	for i, line := range lines {
		drawText(screen, line, 70, 170+float64(i)*28, 1, colWhite, 1)
	}
	drawTextCentered(screen, "PRESS ENTER OR ESC TO RETURN", cx, float64(screenH)-92, 1, colDim, 1)
}

func (g *Game) drawAchievements(screen *ebiten.Image) {
	cx := float64(screenW) / 2
	drawPanel(screen, 40, 24, screenW-80, screenH-48, colPanel, colCyan)
	drawTextCentered(screen, "ACHIEVEMENTS", cx, 42, 2, colCyan, 1)
	drawTextCentered(screen, fmt.Sprintf("%d / %d UNLOCKED   |   ESCAPES %d   |   STARS %d",
		g.achievements.UnlockedCount(), len(g.achievements.Items), g.achievements.TotalEscapes,
		g.achievements.TotalStars()), cx, 78, 1, colDim, 1)

	for i, a := range g.achievements.Items {
		y := 108 + float64(i)*58
		fill := color.RGBA{12, 20, 34, 220}
		accent := colDim
		titleCol := colDim
		if a.Unlocked {
			fill = color.RGBA{12, 52, 65, 240}
			accent = colGold
			titleCol = colGold
		}
		drawPanel(screen, 64, y, screenW-128, 50, fill, accent)
		if a.Unlocked {
			drawGlow(screen, 90, y+25, 20, colGold, 0.6)
			fillCircle(screen, 90, y+25, 7, colGold.rgba(1))
		} else {
			ringCircle(screen, 90, y+25, 7, 1.5, colDim.rgba(0.6))
		}
		drawText(screen, a.Title, 114, y+9, 1, titleCol, 1)
		drawText(screen, a.Description, 114, y+28, 1, colDim, 1)
	}
	drawTextCentered(screen, "PRESS ENTER OR ESC TO RETURN", cx, float64(screenH)-52, 1, colDim, 1)
}
