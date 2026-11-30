package random

import (
	"testing"

	"h5mapgen/internal/generate"
	"h5mapgen/internal/layout"
)

// Every preset takes an underground: a gate per player, all of them reached, with content underground.
func TestUnderground(t *testing.T) {
	for _, p := range Presets {
		for _, u := range []string{"tunnels", "caverns"} {
			for _, players := range []int{2, 3, 4, 6} {
				o := Options{Preset: p.ID, Size: 176, Grid: 20, Players: players, Seed: 7, Underground: u}
				l, err := Generate(o)
				if err != nil {
					t.Fatalf("%s %s %d players: %v", p.ID, u, players, err)
				}
				res, err := generate.Generate(l)
				if err != nil {
					t.Fatalf("%s %s %d players: %v", p.ID, u, players, err)
				}
				gates, under, caves := 0, 0, 0
				for _, ob := range res.Objects {
					if ob.Key == "gate_in" {
						gates++
					}
					if ob.Floor == layout.Underground {
						under++
					}
				}
				for _, r := range l.Under.Relief {
					if r == layout.Cave {
						caves++
					}
				}
				t.Logf("%s %s %d players: %d cave cells, %d gates, %d objects underground of %d, warnings %d", p.ID, u, players, caves, gates, under, len(res.Objects), len(res.Warnings))
				// the caves join every gate underground (cells sharing a side)
				g := l.Grid
				seen := make([]bool, g*g)
				first := l.Objects[len(l.Objects)-players]
				start := int(first.Y)*g + int(first.X)
				seen[start] = true
				queue := []int{start}
				for q := 0; q < len(queue); q++ {
					x, y := queue[q]%g, queue[q]/g
					for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
						if xx, yy := x+d[0], y+d[1]; xx >= 0 && yy >= 0 && xx < g && yy < g && !seen[yy*g+xx] && l.Under.Relief[yy*g+xx] == layout.Cave {
							seen[yy*g+xx] = true
							queue = append(queue, yy*g+xx)
						}
					}
				}
				for _, ob := range l.Objects {
					if ob.Kind == layout.Gate && !seen[int(ob.Y)*g+int(ob.X)] {
						t.Errorf("%s %s %d players: the gate at (%.1f, %.1f) is cut off from the others underground", p.ID, u, players, ob.X, ob.Y)
					}
				}
				if gates != players || under < 5*players {
					t.Errorf("%s %s %d players: %d gates, %d objects underground (warnings %v)", p.ID, u, players, gates, under, res.Warnings)
				}
			}
		}
	}
}
