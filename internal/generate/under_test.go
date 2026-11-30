package generate

import (
	"math"
	"strings"
	"testing"

	"h5mapgen/internal/layout"
)

// caveLayout is a map of two players with an underground: a cavern in the middle joined by tunnels to a
// cave under each player's area, a gate in each player's area, and a cave nobody reaches.
func caveLayout(size int, seed int64) *layout.Layout {
	const g = 16
	l := layout.New(size, g, seed)
	l.Starts = []layout.Start{{X: 2.5, Y: 13.5}, {X: 13.5, Y: 2.5}}
	l.Under = layout.NewUnder(g)
	cave := func(x0, y0, x1, y1 int) {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				l.Under.Relief[y*g+x] = layout.Cave
			}
		}
	}
	cave(5, 5, 10, 10)   // the cavern in the middle
	cave(2, 8, 6, 12)    // under player 1, joined to it
	cave(9, 3, 13, 7)    // under player 2
	cave(13, 13, 15, 15) // a cave with no gate
	for i := 0; i < g*g; i++ {
		if i%g > 7 {
			l.Under.Biomes[i] = "deadland"
		}
	}
	l.Objects = []layout.Object{
		{Kind: layout.Gate, X: 4.5, Y: 10.5},
		{Kind: layout.Gate, X: 11.5, Y: 5.5},
		{Kind: "mine_gold", X: 7.5, Y: 7.5, Floor: layout.Underground},
	}
	return l
}

// The underground: its levels follow the game's walls, the gates come in pairs, and its content is reached
// through them and never overlaps.
func TestUnderground(t *testing.T) {
	for _, size := range []int{136, 216} {
		l := caveLayout(size, int64(size))
		res, err := Generate(l)
		if err != nil {
			t.Fatal(err)
		}
		if res.Under == nil {
			t.Fatal("no underground terrain")
		}
		name := l.Name + " " + string(rune('0'+size/100))
		checkContent(t, name, l, res)
		// the walls: a slope of the distance to the floor, never more than a step between neighbours; heights
		// at level x 9/8 on the walls
		n := size + 1
		lv := res.Under.Grids[7].Data
		for i, v := range lv {
			x, y := i%n, i/n
			if v < 16 || v > 32 {
				t.Fatalf("%s: underground level %d at (%d, %d)", name, v, x, y)
			}
			if x+1 < n && math.Abs(float64(v)-float64(lv[i+1])) > 16 {
				t.Fatalf("%s: a cliff underground at (%d, %d)", name, x, y)
			}
			if v != 16 && math.Abs(float64(res.Under.Height[i])-float64(v)*9/8) > 1e-4 {
				t.Fatalf("%s: height %v at level %d", name, res.Under.Height[i], v)
			}
		}
		count := map[string]int{}
		under := 0
		for _, o := range res.Objects {
			count[o.Key]++
			if o.Floor == layout.Underground {
				under++
			}
		}
		decorUnder := 0
		for _, d := range res.Decor {
			if d.Floor == layout.Underground {
				decorUnder++
				if !strings.Contains(d.Href, "/Subterra/") && !strings.Contains(d.Href, "/Lava/") {
					t.Errorf("%s: %s underground", name, d.Href)
				}
			}
		}
		t.Logf("%s: %d objects underground of %d, %d decorations underground, gates %d/%d, warnings %v", name, under, len(res.Objects), decorUnder, count["gate_in"], count["gate_out"], res.Warnings)
		if count["gate_in"] != 2 || count["gate_out"] != 2 {
			t.Errorf("%s: %d gate entrances and %d exits", name, count["gate_in"], count["gate_out"])
		}
		if under < 10 || decorUnder == 0 {
			t.Errorf("%s: an empty underground", name)
		}
		for _, w := range res.Warnings {
			if strings.Contains(w, "mine_gold") && strings.Contains(w, "object") {
				t.Errorf("%s: the brushed gold mine: %s", name, w)
			}
		}
		// nothing in the cave without a gate
		cs := float64(size) / 16
		for _, o := range res.Objects {
			if o.Floor == layout.Underground && o.X > 13*cs+2 && o.Y > 13*cs+2 {
				t.Errorf("%s: %s in the cave nobody reaches", name, o.Key)
			}
		}
	}
}

// A map without an underground has no gate, and gates need one.
func TestGateNeedsUnderground(t *testing.T) {
	l := caveLayout(136, 1)
	l.Under = nil
	if err := l.Check(); err == nil {
		t.Error("gates without an underground passed the check")
	}
}
