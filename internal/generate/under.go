package generate

import (
	"fmt"
	"math"
	"math/rand"

	"h5mapgen/internal/catalog"
	"h5mapgen/internal/layout"
	"h5mapgen/internal/terrain"
)

// The underground, as the game's maps build it (checked on all 30 of them): a second terrain whose cave
// floor is on the ground level (16) and whose rock stands one step higher (32). The wall between them is
// no cliff but a slope three vertices wide, its levels set by the distance to the floor (21 and 26 along a
// straight wall), with no ramp. The height of a vertex is its level x 9/8 (18 on the floor, 36 on the
// rock). Subterranean gates join the floors: the entrance (Subterranean_Gate_In) on the surface, the exit
// (Subterranean_Gate_Out) underground within a few tiles of the same place, linked by their GroupID.
const (
	rockLevel = terrain.LevelGround + terrain.LevelStep
	wallWidth = 3   // vertices from the cave floor to the top of the rock
	caveBump  = 0.3 // height noise of the cave floor (8 Kingdoms: 17.6 to 18.2)
	floorGap  = 32  // rows of nothing between the floors in the content's tile arrays (farther than any spacing rule)
)

// undergroundLevels returns the level of each vertex of the underground ((size + 1)^2, row = y) and its
// walkable tiles (four corners on the cave floor).
func undergroundLevels(u *layout.Level, size int, cellOf []int) (lvl []int, walk []bool) {
	n := size + 1
	cave := make([]bool, n*n)
	for i, c := range cellOf {
		cave[i] = u.Relief[c] == layout.Cave
	}
	lvl = make([]int, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			i := y*n + x
			if cave[i] {
				lvl[i] = terrain.LevelGround
				continue
			}
			d := float64(wallWidth)
			for dy := -wallWidth; dy <= wallWidth; dy++ {
				for dx := -wallWidth; dx <= wallWidth; dx++ {
					if xx, yy := x+dx, y+dy; xx >= 0 && yy >= 0 && xx < n && yy < n && cave[yy*n+xx] {
						d = math.Min(d, math.Hypot(float64(dx), float64(dy)))
					}
				}
			}
			lvl[i] = terrain.LevelGround + int(float64(rockLevel-terrain.LevelGround)*d/wallWidth)
		}
	}
	walk = make([]bool, size*size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			walk[y*size+x] = cave[y*n+x] && cave[y*n+x+1] && cave[(y+1)*n+x] && cave[(y+1)*n+x+1]
		}
	}
	return lvl, walk
}

// undergroundTerrain builds the terrain of the underground: levels, heights, and the grounds of its cells
// (painted by paint, which adds the tiles to the map's list).
func undergroundTerrain(l *layout.Layout, cellOf []int, rnd *rand.Rand, seed noise, paint func(ter *terrain.Terrain) func(tile string, weight func(i int) float64)) (*terrain.Terrain, []bool) {
	size, n := l.Size, l.Size+1
	ter := terrain.New(size, rnd)
	lvl, walk := undergroundLevels(l.Under, size, cellOf)
	levelData := ter.Grids[terrain.TagLevel].Data
	bump := seed + 7
	for i, v := range lvl {
		levelData[i] = byte(v)
		h := float64(v) * 9 / 8
		x, y := i%n, i/n
		if v == terrain.LevelGround && x > 0 && y > 0 && x < n-1 && y < n-1 {
			flat := true
			for _, d := range neighbours {
				flat = flat && lvl[(y+d[1])*n+x+d[0]] == terrain.LevelGround
			}
			if flat { // away from the walls, whose foot stays on the floor level
				h += caveBump * (2*bump.fbm(float64(x)/6, float64(y)/6, 3) - 1)
			}
		}
		ter.Height[i] = float32(h)
	}
	masks, order := biomeMasks(l.Under.Biomes, cellOf, n)
	add := paint(ter)
	paintBiomes(add, masks, order, n, nil, seed+noise(200))
	return ter, walk
}

// gates places the subterranean gates of the brush, before the rest of the content: the entrance on the
// surface near where it was put, the exit underground nearest to the same place, both with the same
// GroupID. The tile in front of each gate stays free, and hidden routes join the exits of each cave
// (tunnels), so that no object or decoration cuts a gate off.
func (c *content) gates() {
	cs := float64(c.size) / float64(c.l.Grid)
	off := c.size + floorGap
	group := 0
	for i, u := range c.l.Objects {
		if u.Kind != layout.Gate {
			continue
		}
		in := c.putGate("gate_in", int(u.X*cs), int(u.Y*cs), layout.Surface, cs)
		if in < 0 {
			c.warnings = append(c.warnings, fmt.Sprintf("object %d (subterranean gate) has no room on the surface where it was placed", i+1))
			continue
		}
		o := c.objects[in]
		out := c.putGate("gate_out", int(o.X), int(o.Y)+off, layout.Underground, cs)
		if out < 0 {
			c.remove(in)
			c.warnings = append(c.warnings, fmt.Sprintf("object %d (subterranean gate) has no cave below where it was placed", i+1))
			continue
		}
		group++
		c.objects[in].Group, c.objects[out].Group = group, group
		a, b := c.visitTile(in), c.visitTile(out)
		c.jump[a], c.jump[b] = b, a
	}
	c.tunnels()
}

// putGate places a gate near (tx, ty) on a floor, the tile in front of it kept free, and returns its index
// (-1 when it has no room within userSearch cells).
func (c *content) putGate(key string, tx, ty, floor int, cs float64) int {
	for r := 0; r <= int(userSearch*cs); r++ {
		for _, p := range ring(tx, ty, r) {
			if !c.inside(p[0], p[1]) || c.floor(p[1]*c.size+p[0]) != floor {
				continue
			}
			for turns := 0; turns < 4; turns++ {
				if !c.fits(key, p[0], p[1], turns, 1) {
					continue
				}
				front := turn([2]int{0, -2}, turns)
				if fx, fy := p[0]+front[0], p[1]+front[1]; !c.inside(fx, fy) || !c.walk[fy*c.size+fx] || c.occ[fy*c.size+fx] != tFree {
					continue // heroes come out of the gate there
				}
				k := c.put(key, p[0], p[1], turns)
				c.keep[(p[1]+front[1])*c.size+p[0]+front[0]] = true
				return k
			}
		}
	}
	return -1
}

// visitTile returns the tile index of an object's first visit tile.
func (c *content) visitTile(k int) int {
	o := c.objects[k]
	_, active := footprint(catalog.Get(o.Key), int(o.X), int(o.Y), o.Turns)
	return active[0][1]*c.size + active[0][0]
}

// tunnels keeps a hidden route underground from the front of every gate exit to the nearest route or exit
// already joined, so that the gates of a cave stay joined.
func (c *content) tunnels() {
	var fronts []int
	for _, o := range c.objects {
		if o.Key == "gate_out" {
			f := turn([2]int{0, -2}, o.Turns)
			fronts = append(fronts, (int(o.Y)+f[1])*c.size+int(o.X)+f[0])
		}
	}
	if len(fronts) < 2 {
		return
	}
	joined := make([]bool, len(c.walk))
	joined[fronts[0]] = true
	parent := make([]int, len(c.walk))
	for _, f := range fronts[1:] {
		for i := range parent {
			parent[i] = -2
		}
		parent[f] = -1
		queue, end := []int{f}, -1
		for q := 0; q < len(queue) && end < 0; q++ {
			cur := queue[q]
			cx, cy := cur%c.size, cur/c.size
			for _, d := range neighbours {
				x, y := cx+d[0], cy+d[1]
				if !c.on(x, y) {
					continue
				}
				i := y*c.size + x
				if parent[i] != -2 || !c.walk[i] || c.occ[i] != tFree {
					continue
				}
				parent[i] = cur
				if joined[i] {
					end = i
					break
				}
				queue = append(queue, i)
			}
		}
		joined[f] = true
		for t := end; t >= 0; t = parent[t] { // nothing when this cave has no other gate yet
			joined[t], c.keep[t] = true, true
		}
	}
}

// on tells whether (x, y) is a tile of the content's arrays (either floor, or the gap between them).
func (c *content) on(x, y int) bool { return x >= 0 && y >= 0 && x < c.size && y < c.rows }

// floor returns the floor of tile i (the gap between the floors counts as the surface: nothing is there).
func (c *content) floor(i int) int {
	if i/c.size >= c.size+floorGap {
		return layout.Underground
	}
	return layout.Surface
}

// local returns the position of tile i on its floor, and the floor.
func (c *content) local(i int) (x, y, floor int) {
	x, y = i%c.size, i/c.size
	if y >= c.size+floorGap {
		return x, y - c.size - floorGap, layout.Underground
	}
	return x, y, layout.Surface
}

// biomes returns the ground of each cell of a floor.
func (c *content) biomes(floor int) []string {
	if floor == layout.Underground {
		return c.l.Under.Biomes
	}
	return c.l.Biomes
}

// passable tells whether a hero walks on tile i (walkable and free) or steps on it to go through a gate.
func (c *content) passable(i int) bool {
	if c.walk[i] && c.occ[i] == tFree {
		return true
	}
	_, gate := c.jump[i]
	return gate
}

// steps calls fn for every tile next to tile cur, and through a gate for the visit tile at its other end.
func (c *content) steps(cur int, fn func(j int)) {
	cx, cy := cur%c.size, cur/c.size
	for _, d := range neighbours {
		if x, y := cx+d[0], cy+d[1]; c.on(x, y) {
			fn(y*c.size + x)
		}
	}
	if j, ok := c.jump[cur]; ok {
		fn(j)
	}
}
