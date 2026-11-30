// Command catalog reads the game paks and writes internal/catalog/catalog.json: the shared definition and
// footprint of every object the generator places, and the decorations of each biome with how often the
// game's maps use them.
//
//	go run ./cmd/catalog [GAME_FOLDER]     (default G:/__H5__/H5Xdev)
package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"h5mapgen/internal/catalog"
	"h5mapgen/internal/mapfile"
)

// fixed lists the objects placed by name: catalog key, shared file, inline type.
var fixed = []struct{ key, file, typ string }{
	{"mine_wood", "MapObjects/Sawmill.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_ore", "MapObjects/Ore_Pit.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_mercury", "MapObjects/Alchemist_Lab.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_crystal", "MapObjects/Crystal_Cavern.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_sulfur", "MapObjects/Sulfur_Dune.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_gem", "MapObjects/Gem_Pond.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_gold", "MapObjects/Gold_Mine.(AdvMapMineShared).xdb", "AdvMapMine"},
	{"mine_abandoned", "MapObjects/Abandoned_Mine.(AdvMapAbanMineShared).xdb", "AdvMapAbanMine"},
	{"stat_mercenary_camp", "MapObjects/Mercenary_Camp.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_marletto_tower", "MapObjects/Marletto_Tower.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_star_axis", "MapObjects/Star_Axis.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_garden_of_revelation", "MapObjects/Garden_Of_Revelation.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_learning_stone", "MapObjects/Learning_Stone.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_arena", "MapObjects/Arena.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_school_of_magic", "MapObjects/SchoolofMagic.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_library", "MapObjects/LibraryOfEnlightenment.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_tree_of_knowledge", "MapObjects/Tree_of_Knowledge.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_war_academy", "MapObjects/WarAcademy.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_windmill", "MapObjects/Windmill.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_water_wheel", "MapObjects/Water_Wheel.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_mystical_garden", "MapObjects/Mystical_Garden.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_magic_well", "MapObjects/Magic_Well.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_magic_spring", "MapObjects/Magic_Spring.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_rally_flag", "MapObjects/Rally_Flag.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_idol_of_fortune", "MapObjects/Idol_Of_Fortune.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_fountain_of_fortune", "MapObjects/Fountain_Of_Fortune.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_faerie_ring", "MapObjects/Faerie_Ring.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_fountain_of_youth", "MapObjects/Fountain_Of_Youth.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_stables", "MapObjects/Stables.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_temple", "MapObjects/Temple.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_redwood_observatory", "MapObjects/Redwood_Observatory.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"stat_witch_hut", "MapObjects/Witch_Hut.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_trading_post", "MapObjects/Trading_Post.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_tavern", "MapObjects/Tavern.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_black_market", "MapObjects/Black_Market.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_sanctuary", "MapObjects/Sanctuary.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"building_shrine_1", "MapObjects/Shrine_Of_Magic_1.(AdvMapShrineShared).xdb", "AdvMapShrine"},
	{"building_shrine_2", "MapObjects/Shrine_Of_Magic_2.(AdvMapShrineShared).xdb", "AdvMapShrine"},
	{"building_shrine_3", "MapObjects/Shrine_Of_Magic_3.(AdvMapShrineShared).xdb", "AdvMapShrine"},
	{"dwelling_1", "MapObjects/Random/RandomDwelling1.xdb", "AdvMapDwelling"},
	{"dwelling_2", "MapObjects/Random/RandomDwelling2.xdb", "AdvMapDwelling"},
	{"dwelling_3", "MapObjects/Random/RandomDwelling3.xdb", "AdvMapDwelling"},
	{"stat_tomb_of_the_warrior", "MapObjects/TombOfTheWarrior.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"dwelling_refugee_camp", "MapObjects/Special/RefugeeCamp.xdb", "AdvMapDwelling"},
	{"dwelling_elemental_conflux", "MapObjects/Special/ElementalConflux.xdb", "AdvMapDwelling"},
	{"bank_crypt", "MapObjects/Crypt.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_treant_thicket", "MapObjects/TreantThicket.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_gargoyle_stonevault", "MapObjects/GargoyleStonevault.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_dwarven_treasury", "MapObjects/DwarvenTreasury.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_naga_bank", "MapObjects/MagiVault.xdb", "AdvMapBuilding"},
	{"bank_elemental_stockpile", "MapObjects/Elemantal_Stockpile.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_cyclops_stockpile", "MapObjects/Cyclops_Stockpile.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_blood_temple", "MapObjects/WitchBank.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_pyramid", "MapObjects/Pyramid.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"bank_dragon_utopia", "MapObjects/Dragon_Utopia.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"shipyard", "MapObjects/Shipyard.(AdvMapShipyardShared).xdb", "AdvMapShipyard"},
	{"building_lighthouse", "MapObjects/Lighthouse.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"gate_in", "MapObjects/Subterranean_Gate_In.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"gate_out", "MapObjects/Subterranean_Gate_Out.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"water_sea_chest", "MapObjects/Sea_Chest.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"water_footman_wreck", "MapObjects/Water/Shipwrecks_2/FootmanWreck.xdb", "AdvMapTreasure"},
	{"water_peasant_wreck", "MapObjects/Water/Shipwrecks_2/PeasantWreck.xdb", "AdvMapTreasure"},
	{"water_buoy", "MapObjects/Buoy.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"water_mermaids", "MapObjects/Mermaids.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"water_sirens", "MapObjects/Sirens.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"water_whirlpool", "MapObjects/Whirlpool.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"water_wrecked_junk", "MapObjects/Water/Damaged_Boats_2/Demolish_Junk.xdb", "AdvMapBuilding"},
	{"water_wrecked_galley", "MapObjects/Water/Damaged_Boats_2/Demolish_Galley.xdb", "AdvMapBuilding"},
	{"water_wrecked_galleon", "MapObjects/Water/Damaged_Boats_2/Demolish_Galleon.xdb", "AdvMapBuilding"},
	{"water_floatsam", "MapObjects/Floatsam.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"water_sunken_temple", "MapObjects/SunkenTemple.(AdvMapBuildingShared).xdb", "AdvMapBuilding"},
	{"water_aging_junk", "MapObjects/Water/Damaged_Boats_2/Unkempt_Junk.xdb", "AdvMapBuilding"},
	{"water_weatherbeaten_galleon", "MapObjects/Water/Damaged_Boats_2/Unkempt_Galleon.xdb", "AdvMapBuilding"},
	{"res_wood", "MapObjects/Wood.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"res_ore", "MapObjects/Ore.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"res_mercury", "MapObjects/Mercury.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"res_crystal", "MapObjects/Crystal.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"res_sulfur", "MapObjects/Sulfur.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"res_gem", "MapObjects/Gems.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"res_gold", "MapObjects/Gold.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"chest", "MapObjects/Chest.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"campfire", "MapObjects/Campfire.(AdvMapTreasureShared).xdb", "AdvMapTreasure"},
	{"artifact_minor", "MapObjects/Random/Random-Minor.(AdvMapArtifactShared).xdb", "AdvMapArtifact"},
	{"artifact_major", "MapObjects/Random/Random-Major.(AdvMapArtifactShared).xdb", "AdvMapArtifact"},
	{"artifact_relic", "MapObjects/Random/Random-Relic.(AdvMapArtifactShared).xdb", "AdvMapArtifact"},
	{"monster_1", "MapObjects/Random/Random-Monster-L1.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
	{"monster_2", "MapObjects/Random/Random-Monster-L2.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
	{"monster_3", "MapObjects/Random/Random-Monster-L3.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
	{"monster_4", "MapObjects/Random/Random-Monster-L4.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
	{"monster_5", "MapObjects/Random/Random-Monster-L5.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
	{"monster_6", "MapObjects/Random/Random-Monster-L6.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
	{"monster_7", "MapObjects/Random/Random-Monster-L7.(AdvMapMonsterShared).xdb", "AdvMapMonster"},
}

// decorFolders maps a biome to the decoration folder of /MapObjects/; skipped lists subfolders that are not
// scenery (arena props, bridges, lake meshes, light rays).
var decorFolders = map[string]string{
	"grass": "grass", "dirt": "dirt", "sand": "sand", "snow": "snow", "steppe": "taiga", "deadland": "lava",
	"subterrain": "subterra",
	"water":      "water", // rocks in the sea (not a biome: placed on water tiles)
}
var skipped = map[string]bool{"combat_arena": true, "bridges": true, "lakes": true, "rays": true, "ice": true}

// natural tells whether a subterranean decoration is part of the cave (stalagmites, mushrooms, rock columns,
// crystals, craters) and not of a dwarven hall (walls, rails, bridges, torches, doors, planks), which only
// make sense where a mapmaker builds the hall.
func natural(parts []string) bool {
	switch parts[2] {
	case "stoloktites", "mushrooms", "craters":
		return true
	case "columns":
		return !strings.HasPrefix(parts[len(parts)-1], "dwarf_")
	}
	return strings.HasPrefix(parts[2], "crystal")
}

const minUses = 8 // decorations used fewer times on the game's maps are left out

type pakFile struct {
	zip  *zip.ReadCloser
	file *zip.File
}

var (
	reSection = regexp.MustCompile(`(?s)<(blockedTiles|activeTiles)>(.*?)</(?:blockedTiles|activeTiles)>`)
	rePoint   = regexp.MustCompile(`<x>(-?\d+)</x>\s*<y>(-?\d+)</y>`)
	reStatic  = regexp.MustCompile(`(?s)inline\(AdvMapStatic\).*?<Shared href="([^"#]*)`)
	rePair    = regexp.MustCompile(`\[\s+(-?\d+),\s+(-?\d+)\s+\]`)
	rePairs   = regexp.MustCompile(`\[(\s*\[-?\d+,-?\d+\],?)+\s*\]`) // a list of points, on one line
	reSpace   = regexp.MustCompile(`\s+`)
)

func main() {
	game := "G:/__H5__/H5Xdev"
	if len(os.Args) > 1 {
		game = os.Args[1]
	}
	// Later paks override earlier ones: vanilla data first, then the mod
	paks, _ := filepath.Glob(filepath.Join(game, "data", "*.pak"))
	sort.SliceStable(paks, func(i, j int) bool { return rank(paks[i]) < rank(paks[j]) })
	files := map[string]pakFile{} // lower-case path -> file
	var maps []*zip.File
	for _, p := range paks {
		z, err := zip.OpenReader(p)
		check(err)
		for _, f := range z.File {
			name := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
			files[name] = pakFile{z, f}
			if strings.HasPrefix(name, "maps/") && strings.HasSuffix(name, "/map.xdb") {
				maps = append(maps, f)
			}
		}
	}
	h5ms, _ := filepath.Glob(filepath.Join(game, "Maps", "*.h5m"))
	for _, p := range h5ms {
		z, err := zip.OpenReader(p)
		check(err)
		made := false // maps made by this tool (they keep their layout) would weigh its own choices
		for _, f := range z.File {
			made = made || strings.HasSuffix(f.Name, "/"+mapfile.LayoutFile)
		}
		for _, f := range z.File {
			if made {
				break
			}
			if strings.HasSuffix(strings.ToLower(f.Name), "/map.xdb") {
				maps = append(maps, f)
			}
		}
	}

	read := func(path string) (string, error) {
		pf, ok := files[strings.ToLower(strings.TrimPrefix(path, "/"))]
		if !ok {
			return "", fmt.Errorf("%s not found in the paks", path)
		}
		rc, err := pf.file.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		return strings.ReplaceAll(string(data), "\r", ""), err
	}
	waterBased := func(path string) bool {
		s, _ := read(path)
		return strings.Contains(s, "<WaterBased>true</WaterBased>")
	}
	footprint := func(path string) (blocked, active [][2]int, root string, err error) {
		s, err := read(path)
		if err != nil {
			return nil, nil, "", err
		}
		for _, m := range reSection.FindAllStringSubmatch(s, -1) {
			for _, p := range rePoint.FindAllStringSubmatch(m[2], -1) {
				x, _ := strconv.Atoi(p[1])
				y, _ := strconv.Atoi(p[2])
				if m[1] == "blockedTiles" {
					blocked = append(blocked, [2]int{x, y})
				} else {
					active = append(active, [2]int{x, y})
				}
			}
		}
		if i := strings.Index(s, "?>"); i >= 0 {
			s = s[i+2:]
		}
		if m := regexp.MustCompile(`<(\w+)`).FindStringSubmatch(s); m != nil {
			root = m[1]
		}
		return blocked, active, root, nil
	}

	cat := catalog.Catalog{Objects: map[string]catalog.Object{}, Decor: map[string][]catalog.Decor{}}
	for _, o := range fixed {
		blocked, active, root, err := footprint(o.file)
		check(err)
		cat.Objects[o.key] = catalog.Object{Href: "/" + o.file + "#xpointer(/" + root + ")", Type: o.typ, Blocked: blocked, Active: active,
			Water: waterBased(o.file)}
	}

	uses := map[string]int{}
	for _, f := range maps {
		rc, err := f.Open()
		check(err)
		data, err := io.ReadAll(rc)
		rc.Close()
		check(err)
		for _, m := range reStatic.FindAllStringSubmatch(string(data), -1) {
			uses[strings.ToLower(strings.TrimPrefix(m[1], "/"))]++
		}
	}
	for biome, folder := range decorFolders {
		var list []catalog.Decor
		for path, n := range uses {
			parts := strings.Split(path, "/")
			if n < minUses || len(parts) < 3 || parts[0] != "mapobjects" || parts[1] != folder {
				continue
			}
			if len(parts) > 3 && skipped[parts[2]] || folder == "subterra" && !natural(parts) {
				continue
			}
			pf, ok := files[path]
			if !ok {
				continue
			}
			blocked, active, root, err := footprint(path)
			if err != nil || len(active) > 0 || root == "" {
				continue // decorations have no visit tile
			}
			list = append(list, catalog.Decor{
				Href:    "/" + pf.file.Name + "#xpointer(/" + root + ")",
				Group:   group(parts),
				Uses:    n,
				Blocked: blocked,
			})
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].Uses > list[j].Uses || (list[i].Uses == list[j].Uses && list[i].Href < list[j].Href)
		})
		cat.Decor[biome] = list
	}

	data, err := json.MarshalIndent(cat, "", " ")
	check(err)
	data = rePair.ReplaceAll(data, []byte("[$1,$2]")) // one point per line
	data = rePairs.ReplaceAllFunc(data, func(m []byte) []byte { return reSpace.ReplaceAll(m, nil) })
	out := filepath.Join("internal", "catalog", "catalog.json")
	check(os.WriteFile(out, append(data, '\n'), 0o644))
	fmt.Printf("%s: %d objects, %d maps read\n", out, len(cat.Objects), len(maps))
	for _, b := range []string{"grass", "dirt", "sand", "snow", "steppe", "deadland", "subterrain", "water"} {
		big, small, flat := 0, 0, 0
		for _, d := range cat.Decor[b] {
			switch n := len(d.Blocked); {
			case n == 0:
				flat++
			case n <= 4:
				small++
			default:
				big++
			}
		}
		fmt.Printf("  %-10s %3d decorations: %d large, %d small, %d not blocking\n", b, len(cat.Decor[b]), big, small, flat)
	}
}

// group is the subfolder of a decoration (trees, rocks, …), or its folder when it sits at the top.
func group(parts []string) string {
	if len(parts) > 3 {
		return parts[2]
	}
	return parts[1]
}

// rank orders the paks as the game overrides them: vanilla first, then the mod.
func rank(path string) int {
	switch strings.ToLower(filepath.Base(path)) {
	case "data.pak":
		return 0
	case "a2p1-data.pak":
		return 1
	}
	if strings.HasPrefix(strings.ToLower(filepath.Base(path)), "h5x-") {
		return 3
	}
	return 2
}

func check(err error) {
	if err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}
}
