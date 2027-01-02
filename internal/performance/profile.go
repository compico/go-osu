package performance

import (
	"math"
	"sort"
)

// Skills is the order of the skills in Play and in the profile.
var Skills = []string{"stamina", "tenacity", "agility", "precision", "accuracy", "reading", "reaction", "memory"}

const (
	// ProfileTop is how many plays of a skill make its weighted value, like
	// the top plays of the pp.
	ProfileTop = 100
	// ProfileWeight is the weight of a play against the one before it.
	ProfileWeight = 0.95
	// demanding: the plays whose beatmap asks at least this part of the
	// highest value that the player has met in the skill are the ones that
	// show how well it is played (see Efficiency).
	demanding = 0.5
	// OutlierFactor: a beatmap whose value in a skill is more than this many
	// times the best that the player has shown in it is out of reach for now
	// (an extreme map: a 2B one, with invisible objects), and it is left out of
	// the profile, so that the profile is about the maps where a little work
	// brings something.
	OutlierFactor = 2
	// profileBest is how many best plays of a skill are returned.
	profileBest = 5
)

// Play is a replay for the profile: the value of every skill on the beatmap
// and the part the player showed, in the order of Skills.
type Play struct {
	Replay  string
	Beatmap int32
	Info    PlayInfo
	Map     []float64
	Played  []float64
}

// PlayInfo says what was played: the beatmap and the mods.
type PlayInfo struct {
	SetID      int32  `json:"beatmap_set_id"`
	Title      string `json:"song_title"`
	Artist     string `json:"artist_name"`
	Difficulty string `json:"difficulty"`
	Mods       string `json:"mods"`
}

// ProfilePlay is a play in the list of the best ones of a skill.
type ProfilePlay struct {
	Replay  string  `json:"replay"`
	Beatmap int32   `json:"beatmap_id"`
	Played  float64 `json:"played"`
	Map     float64 `json:"map"`
	// Outlier: the map is out of reach, see OutlierFactor.
	Outlier bool `json:"outlier"`
	PlayInfo
}

// SkillProfile is a skill of the player.
type SkillProfile struct {
	Skill string `json:"skill"`
	// Peak is the best single play.
	Peak float64 `json:"peak"`
	// Weighted is the sum of the best plays, one per beatmap, every next one
	// ProfileWeight times less than the one before (like the pp).
	Weighted float64 `json:"weighted"`
	// Level is Weighted divided by the sum of the weights: on the scale of the
	// skill itself, the "typical top play".
	Level float64 `json:"level"`
	// Ceiling is Weighted for a perfect play of the same beatmaps: the same
	// weights over the difficulty of the same best plays. Skills are on
	// different scales, and it is the way to compare them. The maps that are
	// not among the best plays (an extreme map that was failed) are not in it.
	Ceiling float64 `json:"ceiling"`
	// Share is Weighted / Ceiling (0..1): how much of the difficulty of the best
	// plays of the skill the player has converted.
	Share float64 `json:"share"`
	// Efficiency is the part of the skill that was shown (0..1) in the plays
	// of beatmaps that ask for it much, see demanding: it is low when the
	// player gives the skill away where it is needed.
	Efficiency float64 `json:"efficiency"`
	// Plays is the number of the beatmaps that ask for the skill at all.
	Plays int `json:"plays"`
	// Excluded is the number of the beatmaps that are left out as out of
	// reach, see OutlierFactor.
	Excluded int           `json:"excluded"`
	Best     []ProfilePlay `json:"best"`
}

// Profile builds the profile from the plays: for every skill the best play of
// every beatmap is taken, and the top of them is weighted.
func Profile(plays []Play) []SkillProfile {
	out := make([]SkillProfile, len(Skills))
	for i, name := range Skills {
		out[i] = skillProfile(name, i, plays)
	}
	return out
}

// SkillPlays returns the best play of every beatmap in a skill, by the value
// of the skill (the best first), with the out-of-reach maps marked; the beatmaps that do not have the skill are
// left out. skill is a name from Skills, ok is false for another one.
func SkillPlays(skill string, plays []Play) (list []ProfilePlay, ok bool) {
	for i, name := range Skills {
		if name == skill {
			return markOutliers(bestPlays(i, plays)), true
		}
	}
	return nil, false
}

func bestPlays(idx int, plays []Play) []ProfilePlay {
	best := map[int32]ProfilePlay{}
	for _, p := range plays {
		if idx >= len(p.Map) || idx >= len(p.Played) || p.Map[idx] <= 0 {
			continue
		}
		cur, ok := best[p.Beatmap]
		if !ok || p.Played[idx] > cur.Played {
			best[p.Beatmap] = ProfilePlay{Replay: p.Replay, Beatmap: p.Beatmap, Played: p.Played[idx], Map: p.Map[idx], PlayInfo: p.Info}
		}
	}
	list := make([]ProfilePlay, 0, len(best))
	for _, b := range best {
		list = append(list, b)
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].Played != list[b].Played {
			return list[a].Played > list[b].Played
		}
		return list[a].Beatmap < list[b].Beatmap
	})
	return list
}

// markOutliers marks the plays of the beatmaps that are out of reach: their
// value in the skill is over OutlierFactor times the best play in the skill.
func markOutliers(list []ProfilePlay) []ProfilePlay {
	var peak float64
	for _, p := range list {
		peak = max(peak, p.Played)
	}
	for i := range list {
		list[i].Outlier = peak > 0 && list[i].Map > OutlierFactor*peak
	}
	return list
}

func skillProfile(name string, idx int, plays []Play) SkillProfile {
	all := markOutliers(bestPlays(idx, plays))
	list := make([]ProfilePlay, 0, len(all))
	for _, p := range all {
		if !p.Outlier {
			list = append(list, p)
		}
	}

	sp := SkillProfile{Skill: name, Plays: len(list), Excluded: len(all) - len(list), Best: []ProfilePlay{}}
	if len(list) == 0 {
		return sp
	}
	sp.Peak = list[0].Played

	var sumW, w float64 = 0, 1
	for i, p := range list {
		if i >= ProfileTop {
			break
		}
		sp.Weighted += w * p.Played
		sumW += w
		w *= ProfileWeight
	}
	sp.Level = sp.Weighted / sumW

	// The ceiling: the same weights over the difficulty of the same plays.
	w = 1
	for i, p := range list {
		if i >= ProfileTop {
			break
		}
		sp.Ceiling += w * p.Map
		w *= ProfileWeight
	}
	if sp.Ceiling > 0 {
		sp.Share = sp.Weighted / sp.Ceiling
	}

	// The reference of "asks much" is the 95th percentile of the maps, not the
	// hardest one: a single extreme map must not decide which maps count.
	maps := make([]float64, len(list))
	for i, p := range list {
		maps[i] = p.Map
	}
	sort.Float64s(maps)
	topMap := maps[max(0, int(math.Ceil(0.95*float64(len(maps))))-1)]
	var shown, asked float64
	for _, p := range list {
		if p.Map >= demanding*topMap {
			shown += p.Played
			asked += p.Map
		}
	}
	if asked > 0 {
		sp.Efficiency = shown / asked
	}
	sp.Best = list[:min(profileBest, len(list))]
	return sp
}
