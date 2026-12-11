package main

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/png"
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	appVersion = "v1.1.0"
	gridSize   = 15
	tileSize   = 44
	hudHeight  = 76
	screenW    = gridSize * tileSize
	worldH     = gridSize * tileSize
	screenH    = worldH + hudHeight

	// A hunter that could walk to you in fewer steps than this starts the heartbeat warning.
	dangerRangeSteps = 7.0
)

//go:embed assets/icon.png
var appIconPNG []byte

type Screen int

const (
	ScreenMenu Screen = iota
	ScreenLevelSelect
	ScreenPlaying
	ScreenPaused
	ScreenSettings
	ScreenAchievements
	ScreenHelp
	ScreenAbout
	ScreenGameOver
	ScreenWon
	ScreenComplete
)

type Pulse struct {
	X, Y, Radius, MaxRadius, Alpha float64
	IsDecoy                        bool
	IsNoise                        bool
}

type EnemyState int

const (
	StateIdle EnemyState = iota
	StateInvestigating
)

type Enemy struct {
	X, Y, TargetX, TargetY float64
	State                  EnemyState
	Alpha, Speed, HearDist float64
	StuckTicks             int
	AlertTimer             int

	// post and patrol (see ai.go)
	HomeX, HomeY     float64
	PatrolX, PatrolY float64
	PatrolWait       int
	Patrolling       bool
}

type Game struct {
	screen                             Screen
	menuIndex                          int
	levelSelectIndex                   int
	muted                              bool
	showHints                          bool
	shakeOn                            bool
	levelIdx                           int
	grid                               [gridSize][gridSize]int
	wallAlpha                          [gridSize][gridSize]float64
	playerX, playerY, facingX, facingY float64
	keyX, keyY, keyAlpha               float64
	hasKey                             bool
	exitX, exitY, exitAlpha            float64
	decoysLeft, pulsesUsed             int
	decoysUsedInLevel                  int
	sprintedInLevel                    bool
	pulses                             []Pulse
	enemies                            []Enemy
	sounds                             *SoundBank
	achievements                       *AchievementManager
	moveNoiseClock                     int
	stepSoundClock                     int
	resetConfirmTimer                  int

	// presentation
	ticks      int // global animation clock
	levelTicks int // frames spent in the current level
	particles  []Particle
	shake      float64
	danger     float64 // 0..1, how close the nearest hunter is
	heartClock int
	beat       float64 // 1 right after a heartbeat, fades to 0
	trailClock int
	canvas     *ebiten.Image
	lastStars  int
	newBest    bool
	winTicks   int
}

func NewGame() *Game {
	g := &Game{
		sounds:       NewSoundBank(),
		achievements: NewAchievementManager(),
		screen:       ScreenMenu,
		showHints:    true,
		shakeOn:      true,
	}
	g.sounds.StartAmbient()
	return g
}

func (g *Game) toggleMute() {
	g.muted = !g.muted
	if g.muted {
		g.sounds.SetAmbientLevel(0)
	} else {
		g.sounds.SetAmbientLevel(1)
	}
}

// starRating: 3 stars at or under par echoes, 2 within two of par, otherwise 1.
func starRating(pulsesUsed, par int) int {
	if pulsesUsed <= par {
		return 3
	}
	if pulsesUsed <= par+2 {
		return 2
	}
	return 1
}

func (g *Game) loadLevel(idx int) {
	if idx >= len(Levels) {
		g.screen = ScreenComplete
		if g.achievements.Unlock("campaign_clear") {
			g.play(g.sounds.achieveWave)
		}
		return
	}
	lvl := Levels[idx]
	g.levelIdx = idx
	g.grid = lvl.Grid
	g.wallAlpha = [gridSize][gridSize]float64{}
	g.playerX = float64(lvl.PlayerX)*tileSize + tileSize/2
	g.playerY = float64(lvl.PlayerY)*tileSize + tileSize/2
	g.facingX, g.facingY = 1, 0
	g.keyX = float64(lvl.KeyX)*tileSize + tileSize/2
	g.keyY = float64(lvl.KeyY)*tileSize + tileSize/2
	g.keyAlpha, g.hasKey = 0, false
	g.exitX = float64(lvl.ExitX)*tileSize + tileSize/2
	g.exitY = float64(lvl.ExitY)*tileSize + tileSize/2
	g.exitAlpha = 0
	g.decoysLeft = lvl.MaxDecoys
	g.pulsesUsed = 0
	g.decoysUsedInLevel = 0
	g.sprintedInLevel = false
	g.pulses = nil
	g.enemies = make([]Enemy, len(lvl.Enemies))
	for i, es := range lvl.Enemies {
		r, c := g.nearestFloorCell(es.Y, es.X)
		hx := float64(c)*tileSize + tileSize/2
		hy := float64(r)*tileSize + tileSize/2
		g.enemies[i] = Enemy{
			X:          hx,
			Y:          hy,
			HomeX:      hx,
			HomeY:      hy,
			State:      StateIdle,
			Speed:      es.Speed,
			HearDist:   es.HearDist * tileSize,
			PatrolWait: 60 + i*25,
		}
	}
	g.moveNoiseClock = 0
	g.stepSoundClock = 0
	g.particles = nil
	g.shake = 0
	g.danger = 0
	g.heartClock = 0
	g.beat = 0
	g.trailClock = 0
	g.levelTicks = 0
	g.screen = ScreenPlaying
}

func (g *Game) emitPulse(x, y, maxRadius float64, isDecoy bool) {
	g.pulses = append(g.pulses, Pulse{
		X: x, Y: y, Radius: 4, MaxRadius: maxRadius, Alpha: 1, IsDecoy: isDecoy,
	})
	if isDecoy {
		g.decoysUsedInLevel++
		g.achievements.TotalDecoys++
		g.achievements.save()
		if g.achievements.TotalDecoys >= 5 {
			if g.achievements.Unlock("master_deceiver") {
				g.play(g.sounds.achieveWave)
			}
		}
		g.play(g.sounds.decoyWave)
		g.burst(x, y, 14, 2.6, colAmber, 2.2)
	} else {
		g.pulsesUsed++
		g.play(g.sounds.pulseWave)
		g.burst(x, y, 10, 2.2, colCyan, 1.8)
	}
	g.alertEnemiesAt(x, y, 1.0)
}

func (g *Game) alertEnemiesAt(x, y, hearMultiplier float64) {
	playedAlert := false
	for i := range g.enemies {
		e := &g.enemies[i]
		if math.Hypot(e.X-x, e.Y-y) <= e.HearDist*hearMultiplier {
			if e.State == StateIdle && !playedAlert {
				g.play(g.sounds.alertWave)
				g.addShake(3)
				playedAlert = true
			}
			e.State = StateInvestigating
			e.TargetX = x
			e.TargetY = y
			e.StuckTicks = 0
			e.AlertTimer = 50
			e.Patrolling = false
			e.PatrolWait = 0
		}
	}
}

func (g *Game) play(data []byte) {
	if !g.muted {
		g.sounds.Play(data)
	}
}

func (g *Game) collidesWithWall(nx, ny, radius float64, reveal bool) bool {
	minC, maxC := int((nx-radius)/tileSize), int((nx+radius)/tileSize)
	minR, maxR := int((ny-radius)/tileSize), int((ny+radius)/tileSize)
	for r := minR; r <= maxR; r++ {
		for c := minC; c <= maxC; c++ {
			if r < 0 || r >= gridSize || c < 0 || c >= gridSize {
				return true
			}
			cell := g.grid[r][c]
			if cell == 1 || (cell == 2 && !g.hasKey) {
				if reveal && g.wallAlpha[r][c] < 0.35 {
					g.wallAlpha[r][c] = 0.35
				}
				return true
			}
		}
	}
	return false
}

func (g *Game) moveEnemyToward(e *Enemy, goalX, goalY float64) bool {
	startC := int(e.X / tileSize)
	startR := int(e.Y / tileSize)
	goalC := int(goalX / tileSize)
	goalR := int(goalY / tileSize)

	wpX, wpY := goalX, goalY
	if startR != goalR || startC != goalC {
		if nextR, nextC, ok := findNextGridStep(&g.grid, startR, startC, goalR, goalC, g.hasKey); ok {
			wpX = float64(nextC)*tileSize + float64(tileSize)/2
			wpY = float64(nextR)*tileSize + float64(tileSize)/2
		}
	}

	dx, dy := wpX-e.X, wpY-e.Y
	dist := math.Hypot(dx, dy)
	if dist < 1e-6 {
		return false
	}
	nx, ny := dx/dist, dy/dist
	moved := false

	stepX := nx * e.Speed
	if math.Abs(stepX) > dist {
		stepX = nx * dist
	}
	if !g.collidesWithWall(e.X+stepX, e.Y, 9, false) {
		e.X += stepX
		moved = true
	}

	stepY := ny * e.Speed
	if math.Abs(stepY) > dist {
		stepY = ny * dist
	}
	if !g.collidesWithWall(e.X, e.Y+stepY, 9, false) {
		e.Y += stepY
		moved = true
	}

	if !moved {
		slide := e.Speed * 0.7
		if math.Abs(nx) >= math.Abs(ny) {
			if !g.collidesWithWall(e.X, e.Y+slide, 9, false) {
				e.Y += slide
				moved = true
			} else if !g.collidesWithWall(e.X, e.Y-slide, 9, false) {
				e.Y -= slide
				moved = true
			}
		} else {
			if !g.collidesWithWall(e.X+slide, e.Y, 9, false) {
				e.X += slide
				moved = true
			} else if !g.collidesWithWall(e.X-slide, e.Y, 9, false) {
				e.X -= slide
				moved = true
			}
		}
	}
	return moved
}

func (g *Game) Update() error {
	g.ticks++
	g.achievements.UpdateToast()
	g.updateFX()
	if g.resetConfirmTimer > 0 {
		g.resetConfirmTimer--
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyF10) {
		g.toggleMute()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}

	if g.screen == ScreenMenu {
		const menuCount = 6
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyS) {
			g.menuIndex = (g.menuIndex + 1) % menuCount
			g.play(g.sounds.uiWave)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyW) {
			g.menuIndex = (g.menuIndex + menuCount - 1) % menuCount
			g.play(g.sounds.uiWave)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			g.play(g.sounds.uiWave)
			switch g.menuIndex {
			case 0:
				g.levelSelectIndex = minInt(g.achievements.MaxUnlockedLevel, len(Levels)-1)
				g.screen = ScreenLevelSelect
			case 1:
				g.screen = ScreenAchievements
			case 2:
				g.screen = ScreenHelp
			case 3:
				g.resetConfirmTimer = 0
				g.screen = ScreenSettings
			case 4:
				g.screen = ScreenAbout
			case 5:
				return ebiten.Termination
			}
		}
		return nil
	}

	if g.screen == ScreenLevelSelect {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			g.screen = ScreenMenu
			return nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyS) {
			g.levelSelectIndex = (g.levelSelectIndex + 1) % len(Levels)
			g.play(g.sounds.uiWave)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyW) {
			g.levelSelectIndex = (g.levelSelectIndex + len(Levels) - 1) % len(Levels)
			g.play(g.sounds.uiWave)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) {
			g.levelSelectIndex = minInt(g.levelSelectIndex+7, len(Levels)-1)
			g.play(g.sounds.uiWave)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) {
			g.levelSelectIndex = maxInt(g.levelSelectIndex-7, 0)
			g.play(g.sounds.uiWave)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			if g.levelSelectIndex <= g.achievements.MaxUnlockedLevel {
				g.loadLevel(g.levelSelectIndex)
			} else {
				g.play(g.sounds.bumpWave)
			}
		}
		return nil
	}

	if g.screen == ScreenAchievements || g.screen == ScreenHelp || g.screen == ScreenAbout {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			g.screen = ScreenMenu
		}
		return nil
	}

	if g.screen == ScreenSettings {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			g.screen = ScreenMenu
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyM) {
			g.toggleMute()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyH) {
			g.showHints = !g.showHints
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyV) {
			g.shakeOn = !g.shakeOn
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyDelete) || inpututil.IsKeyJustPressed(ebiten.KeyBackspace) {
			if g.resetConfirmTimer > 0 {
				g.achievements.ResetAll()
				g.resetConfirmTimer = 0
				g.play(g.sounds.bumpWave)
			} else {
				g.resetConfirmTimer = 180
			}
		}
		return nil
	}

	if g.screen == ScreenPaused {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			g.screen = ScreenPlaying
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyR) {
			g.loadLevel(g.levelIdx)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyM) {
			g.screen = ScreenMenu
		}
		return nil
	}

	if g.screen == ScreenGameOver || g.screen == ScreenWon || g.screen == ScreenComplete {
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			switch g.screen {
			case ScreenGameOver:
				g.loadLevel(g.levelIdx)
			case ScreenWon:
				g.loadLevel(g.levelIdx + 1)
			case ScreenComplete:
				g.loadLevel(0)
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			g.screen = ScreenMenu
		}
		return nil
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.screen = ScreenPaused
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.loadLevel(g.levelIdx)
		return nil
	}

	var dx, dy float64
	if ebiten.IsKeyPressed(ebiten.KeyArrowLeft) || ebiten.IsKeyPressed(ebiten.KeyA) {
		dx--
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowRight) || ebiten.IsKeyPressed(ebiten.KeyD) {
		dx++
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowUp) || ebiten.IsKeyPressed(ebiten.KeyW) {
		dy--
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowDown) || ebiten.IsKeyPressed(ebiten.KeyS) {
		dy++
	}

	sprinting := ebiten.IsKeyPressed(ebiten.KeyShift)
	if dx != 0 || dy != 0 {
		l := math.Hypot(dx, dy)
		dx /= l
		dy /= l
		g.facingX, g.facingY = dx, dy
		speed := 2.3
		if sprinting {
			speed = 3.7
			g.sprintedInLevel = true
		}
		bumped := false
		if !g.collidesWithWall(g.playerX+dx*speed, g.playerY, 9, true) {
			g.playerX += dx * speed
		} else {
			bumped = true
		}
		if !g.collidesWithWall(g.playerX, g.playerY+dy*speed, 9, true) {
			g.playerY += dy * speed
		} else {
			bumped = true
		}

		g.trailClock++
		if g.trailClock%5 == 0 {
			if sprinting {
				g.burst(g.playerX, g.playerY, 2, 0.9, colDim, 1.6)
			} else {
				g.burst(g.playerX, g.playerY, 1, 0.3, colCyan, 1.4)
			}
		}

		if sprinting {
			g.stepSoundClock++
			if g.stepSoundClock >= 14 {
				g.stepSoundClock = 0
				g.play(g.sounds.stepWave)
				g.pulses = append(g.pulses, Pulse{
					X: g.playerX, Y: g.playerY, Radius: 2, MaxRadius: 1.4 * tileSize, Alpha: 0.65, IsNoise: true,
				})
				g.alertEnemiesAt(g.playerX, g.playerY, 0.72)
			}
		} else {
			g.stepSoundClock = 0
		}

		g.moveNoiseClock++
		if bumped && g.moveNoiseClock%10 == 0 {
			g.play(g.sounds.bumpWave)
		}
	} else {
		g.moveNoiseClock = 0
		g.stepSoundClock = 0
		g.trailClock = 0
	}

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.emitPulse(g.playerX, g.playerY, 4.2*tileSize, false)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyQ) && g.decoysLeft > 0 {
		g.decoysLeft--
		tx := g.playerX + g.facingX*3*tileSize
		ty := g.playerY + g.facingY*3*tileSize
		tx = math.Max(tileSize, math.Min(float64(screenW-tileSize), tx))
		ty = math.Max(tileSize, math.Min(float64(worldH-tileSize), ty))
		g.emitPulse(tx, ty, 2.6*tileSize, true)
	}

	g.levelTicks++
	g.updateWorld()
	return nil
}

// revealMap lights up walls, doors, the key and the exit that a sonar pulse has reached.
func (g *Game) revealMap(p Pulse) {
	for r := 0; r < gridSize; r++ {
		for c := 0; c < gridSize; c++ {
			if g.grid[r][c] == cellWall || g.grid[r][c] == cellDoor {
				cx := float64(c*tileSize + tileSize/2)
				cy := float64(r*tileSize + tileSize/2)
				if math.Hypot(cx-p.X, cy-p.Y) <= p.Radius {
					g.wallAlpha[r][c] = math.Max(g.wallAlpha[r][c], p.Alpha)
				}
			}
		}
	}
	if !g.hasKey && math.Hypot(g.keyX-p.X, g.keyY-p.Y) <= p.Radius {
		g.keyAlpha = math.Max(g.keyAlpha, p.Alpha)
	}
	if math.Hypot(g.exitX-p.X, g.exitY-p.Y) <= p.Radius {
		g.exitAlpha = math.Max(g.exitAlpha, p.Alpha)
	}
}

// revealEnemies shows every hunter the pulse has reached (sonar and decoy pulses both do this).
func (g *Game) revealEnemies(p Pulse) {
	for i := range g.enemies {
		if math.Hypot(g.enemies[i].X-p.X, g.enemies[i].Y-p.Y) <= p.Radius {
			g.enemies[i].Alpha = math.Max(g.enemies[i].Alpha, p.Alpha)
		}
	}
}

func (g *Game) updateWorld() {
	for r := 0; r < gridSize; r++ {
		for c := 0; c < gridSize; c++ {
			g.wallAlpha[r][c] = math.Max(0, g.wallAlpha[r][c]-0.009)
		}
	}
	g.keyAlpha = math.Max(0, g.keyAlpha-0.009)
	g.exitAlpha = math.Max(0, g.exitAlpha-0.009)

	active := g.pulses[:0]
	for _, p := range g.pulses {
		step := 4.5
		if p.IsNoise {
			step = 2.6
		}
		p.Radius += step
		p.Alpha = 1 - p.Radius/p.MaxRadius
		if p.Alpha <= 0 {
			continue
		}
		active = append(active, p)
		if p.IsNoise {
			continue
		}
		// A decoy only lures hunters (and shows them running to it); it does not map the level.
		if !p.IsDecoy {
			g.revealMap(p)
		}
		g.revealEnemies(p)
	}
	g.pulses = active

	// proximity warning: heartbeat + red screen edge, stronger the closer a hunter is
	target := clamp01(1 - float64(g.hunterSteps())/dangerRangeSteps)
	g.danger += (target - g.danger) * 0.1
	if target > 0.05 {
		g.heartClock--
		if g.heartClock <= 0 {
			g.play(g.sounds.heartWave)
			g.heartClock = int(70 - 48*target)
			g.beat = 1
		}
	} else {
		g.heartClock = 0
	}

	for i := range g.enemies {
		e := &g.enemies[i]
		e.Alpha = math.Max(0, e.Alpha-0.012)
		if e.AlertTimer > 0 {
			e.AlertTimer--
		}
		if e.State == StateInvestigating {
			dist := math.Hypot(e.TargetX-e.X, e.TargetY-e.Y)
			if dist < 6 {
				e.State = StateIdle
				e.StuckTicks = 0
			} else {
				moved := g.moveEnemyToward(e, e.TargetX, e.TargetY)
				if !moved {
					e.StuckTicks++
					if e.StuckTicks > 40 {
						e.State = StateIdle
						e.StuckTicks = 0
					}
				} else {
					e.StuckTicks = 0
				}
			}
		} else {
			g.updateIdleEnemy(e)
		}
		if math.Hypot(g.playerX-e.X, g.playerY-e.Y) < 18 {
			g.killPlayer()
			return
		}
	}

	if !g.hasKey && math.Hypot(g.playerX-g.keyX, g.playerY-g.keyY) < 20 {
		g.hasKey = true
		g.play(g.sounds.keyWave)
		g.burst(g.keyX, g.keyY, 28, 3.2, colGold, 2.2)
		for r := range g.grid {
			for c := range g.grid[r] {
				if g.grid[r][c] == cellDoor {
					g.grid[r][c] = cellWalkable
				}
			}
		}
	}

	if g.hasKey && math.Hypot(g.playerX-g.exitX, g.playerY-g.exitY) < 22 {
		g.handleLevelWin()
	}
}

func (g *Game) killPlayer() {
	g.screen = ScreenGameOver
	g.play(g.sounds.loseWave)
	g.burst(g.playerX, g.playerY, 44, 4, colRed, 2.6)
	g.addShake(16)
}

func (g *Game) handleLevelWin() {
	g.screen = ScreenWon
	g.play(g.sounds.winWave)
	g.burst(g.exitX, g.exitY, 46, 3.6, colGreen, 2.4)

	lvl := Levels[g.levelIdx]
	g.lastStars = starRating(g.pulsesUsed, lvl.ParEchoes)
	g.newBest = g.achievements.SetStars(g.levelIdx, g.lastStars)

	if g.levelIdx+1 > g.achievements.MaxUnlockedLevel && g.levelIdx+1 < len(Levels) {
		g.achievements.MaxUnlockedLevel = g.levelIdx + 1
	}
	g.achievements.TotalEscapes++
	g.achievements.save()

	anyNew := false
	if g.achievements.Unlock("first_escape") {
		anyNew = true
	}
	if g.pulsesUsed <= 2 {
		if g.achievements.Unlock("ghost_runner") {
			anyNew = true
		}
	}
	if !g.sprintedInLevel {
		if g.achievements.Unlock("silent_step") {
			anyNew = true
		}
	}
	if g.decoysUsedInLevel == 0 {
		if g.achievements.Unlock("pure_instinct") {
			anyNew = true
		}
	}
	for _, e := range g.enemies {
		if e.State == StateInvestigating {
			if g.achievements.Unlock("close_call") {
				anyNew = true
			}
			break
		}
	}
	if g.lastStars == 3 {
		if g.achievements.Unlock("star_collector") {
			anyNew = true
		}
		g.play(g.sounds.starWave)
	}
	if g.achievements.TotalStars() >= 30 {
		if g.achievements.Unlock("constellation") {
			anyNew = true
		}
	}
	if anyNew {
		g.play(g.sounds.achieveWave)
	}
}

func boolFloat(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (g *Game) Layout(_, _ int) (int, int) { return screenW, screenH }

func main() {
	if img, _, err := image.Decode(bytes.NewReader(appIconPNG)); err == nil {
		ebiten.SetWindowIcon([]image.Image{img})
	}
	ebiten.SetWindowSize(screenW, screenH)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("Signal Echo")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
