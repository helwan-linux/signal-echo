package main

import (
	"math"
	"math/rand"
)

const (
	// The first sectors keep hunters standing guard so the basics can be learned in peace;
	// from this level index on they also pace slowly around their post.
	patrolFromLevel   = 5
	patrolRadiusTiles = 2
	patrolSpeedScale  = 0.4 // fraction of hunting speed used while patrolling / returning
)

// nearestFloorCell finds the closest walkable cell to (r, c); used to rescue a hunter whose
// spawn point was authored inside a wall.
func (g *Game) nearestFloorCell(r, c int) (int, int) {
	if r >= 0 && r < gridSize && c >= 0 && c < gridSize && g.grid[r][c] == cellWalkable {
		return r, c
	}
	for radius := 1; radius <= 4; radius++ {
		for dr := -radius; dr <= radius; dr++ {
			for dc := -radius; dc <= radius; dc++ {
				nr, nc := r+dr, c+dc
				if nr < 0 || nr >= gridSize || nc < 0 || nc >= gridSize {
					continue
				}
				if g.grid[nr][nc] == cellWalkable {
					return nr, nc
				}
			}
		}
	}
	return r, c
}

// updateIdleEnemy runs for hunters that are not chasing a sound: walk back to the post if
// they strayed, otherwise (from patrolFromLevel on) wander a little around it.
func (g *Game) updateIdleEnemy(e *Enemy) {
	if e.PatrolWait > 0 {
		e.PatrolWait--
		return
	}

	homeDist := math.Hypot(e.HomeX-e.X, e.HomeY-e.Y)
	if !e.Patrolling {
		if homeDist > (patrolRadiusTiles+1)*tileSize {
			// strayed too far while investigating: head back to the post
			e.PatrolX, e.PatrolY = e.HomeX, e.HomeY
			e.Patrolling = true
		} else if g.levelIdx >= patrolFromLevel {
			hr := int(e.HomeY / tileSize)
			hc := int(e.HomeX / tileSize)
			for try := 0; try < 8 && !e.Patrolling; try++ {
				r := hr + rand.Intn(2*patrolRadiusTiles+1) - patrolRadiusTiles
				c := hc + rand.Intn(2*patrolRadiusTiles+1) - patrolRadiusTiles
				if r < 0 || r >= gridSize || c < 0 || c >= gridSize || g.grid[r][c] != cellWalkable {
					continue
				}
				e.PatrolX = float64(c)*tileSize + tileSize/2
				e.PatrolY = float64(r)*tileSize + tileSize/2
				e.Patrolling = true
			}
			if !e.Patrolling {
				e.PatrolWait = 90
			}
		}
		if !e.Patrolling {
			return
		}
	}

	if math.Hypot(e.PatrolX-e.X, e.PatrolY-e.Y) < 5 {
		e.Patrolling = false
		e.StuckTicks = 0
		e.PatrolWait = 70 + rand.Intn(90)
		return
	}

	hunting := e.Speed
	e.Speed = hunting * patrolSpeedScale
	moved := g.moveEnemyToward(e, e.PatrolX, e.PatrolY)
	e.Speed = hunting

	if moved {
		e.StuckTicks = 0
		return
	}
	e.StuckTicks++
	if e.StuckTicks > 30 {
		e.Patrolling = false
		e.StuckTicks = 0
		e.PatrolWait = 60
	}
}

// hunterSteps returns how many grid steps the nearest hunter would need to reach the player,
// walking around walls and closed gates (999 if none can). Used for the heartbeat warning.
func (g *Game) hunterSteps() int {
	pr := int(g.playerY / tileSize)
	pc := int(g.playerX / tileSize)
	if pr < 0 || pr >= gridSize || pc < 0 || pc >= gridSize {
		return 999
	}
	var dist [gridSize][gridSize]int
	for r := range dist {
		for c := range dist[r] {
			dist[r][c] = -1
		}
	}
	type cell struct{ r, c int }
	queue := make([]cell, 0, gridSize*gridSize)
	dist[pr][pc] = 0
	queue = append(queue, cell{pr, pc})
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		for _, d := range dirs {
			nr, nc := cur.r+d[0], cur.c+d[1]
			if !isPassable(&g.grid, nr, nc, g.hasKey) || dist[nr][nc] != -1 {
				continue
			}
			dist[nr][nc] = dist[cur.r][cur.c] + 1
			queue = append(queue, cell{nr, nc})
		}
	}
	best := 999
	for i := range g.enemies {
		er := int(g.enemies[i].Y / tileSize)
		ec := int(g.enemies[i].X / tileSize)
		if er < 0 || er >= gridSize || ec < 0 || ec >= gridSize {
			continue
		}
		if d := dist[er][ec]; d >= 0 && d < best {
			best = d
		}
	}
	return best
}
