package osuapi

import (
	"cmp"
	"errors"
	"slices"

	"github.com/compico/go-osu/internal/http/response"
	"github.com/compico/go-osu/internal/performance"
	"github.com/compico/go-osu/internal/repository"
	"github.com/compico/go-osu/internal/service"
	"github.com/gofiber/fiber/v3"
)

// nearShare is the part of a map that a play has closed to be "almost there".
const nearShare = 0.5

// OsuReplaysHandler serves the skills that the player showed in the replays of
// the library (see package performance).
type OsuReplaysHandler struct {
	replays *service.ReplayScanner
}

func NewOsuReplaysHandler(replays *service.ReplayScanner) *OsuReplaysHandler {
	return &OsuReplaysHandler{replays: replays}
}

// OfBeatmap serves GET /api/osu/songs/:difficulty_id/replays: the calculated
// replays of the beatmap, newest first, without the curves.
func (h *OsuReplaysHandler) OfBeatmap(ctx fiber.Ctx) error {
	diffID := fiber.Params[int32](ctx, "difficulty_id", -100)
	if diffID == -100 {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid difficulty_id"})
	}
	rows, err := h.replays.ReplaysOfBeatmap(ctx, diffID)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	out := make([]response.ReplayResponse, 0, len(rows))
	for _, row := range rows {
		r, err := response.NewReplayResponse(row, false)
		if err != nil {
			return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		out = append(out, r)
	}
	return ctx.JSON(fiber.Map{"beatmap_id": diffID, "replays": out})
}

const (
	defaultReplaysLimit = 50
	maxReplaysLimit     = 200
)

// List serves GET /api/osu/replays?limit=&offset=&sort=: all the calculated
// replays, a page at a time (limit 50 by default, 200 at most). sort is "date"
// (default, the newest first) or a skill (stamina, tenacity, agility,
// precision, accuracy, reading, reaction, memory): the highest value of the
// skill that was shown first.
func (h *OsuReplaysHandler) List(ctx fiber.Ctx) error {
	limit := fiber.Query[int](ctx, "limit", defaultReplaysLimit)
	offset := fiber.Query[int](ctx, "offset", 0)
	if limit < 1 || limit > maxReplaysLimit || offset < 0 {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "limit must be 1..200 and offset must not be negative",
		})
	}
	sort := repository.ReplaySort(ctx.Query("sort", "date"))
	if !sort.Valid() {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Unknown sort"})
	}
	page, err := h.replays.ListReplays(ctx, limit, offset, sort)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	out, err := response.NewReplayListResponse(page.Items, page.Total, limit, offset)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return ctx.JSON(out)
}

// Profile serves GET /api/osu/profile: the skills of the player, built from
// the best play of every beatmap, weighted like the pp (see performance.Profile).
func (h *OsuReplaysHandler) Profile(ctx fiber.Ctx) error {
	skills, replays, err := h.replays.Profile(ctx)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return ctx.JSON(fiber.Map{
		"replays": replays,
		"top":     performance.ProfileTop,
		"weight":  performance.ProfileWeight,
		"skills":  skills,
	})
}

// Export serves GET /api/osu/replays/:name/export: a zip with the files of the
// replay and what the calculation took and gave (see ReplayScanner.ExportReplay).
func (h *OsuReplaysHandler) Export(ctx fiber.Ctx) error {
	name := ctx.Params("name")
	data, err := h.replays.ExportReplay(ctx, name)
	if errors.Is(err, service.ErrReplayNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Replay not found"})
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	ctx.Set(fiber.HeaderContentType, "application/zip")
	ctx.Set(fiber.HeaderContentDisposition, `attachment; filename="`+name+`.zip"`)
	return ctx.Send(data)
}

// SkillPlays serves GET /api/osu/profile/:skill?sort=&limit=&offset=: the best
// plays of the skill, to see which maps it suffers on. It is the list of the
// top performance.ProfileTop plays (the ones that make the value of the skill),
// not of every map played; the maps that are out of reach
// (performance.OutlierFactor) are left out unless outliers=true. sort is:
//   - "near" (default): the plays that are half closed or more, the biggest part
//     that is left first: a little push there brings the most;
//   - "loss": the most lost, map - played;
//   - "share": the lowest played / map;
//   - "played": the best first.
//
// limit is 20 by default, 100 at most; offset pages through the list.
func (h *OsuReplaysHandler) SkillPlays(ctx fiber.Ctx) error {
	limit := fiber.Query[int](ctx, "limit", 20)
	offset := fiber.Query[int](ctx, "offset", 0)
	sortBy := ctx.Query("sort", "near")
	if limit < 1 || limit > performance.ProfileTop || offset < 0 || (sortBy != "near" && sortBy != "loss" && sortBy != "share" && sortBy != "played") {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "limit must be 1..100, offset not negative, sort is near, loss, share or played"})
	}
	list, ok, err := h.replays.SkillPlays(ctx, ctx.Params("skill"))
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if !ok {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Unknown skill"})
	}
	if ctx.Query("outliers") != "true" {
		// the maps that are out of reach are left out, like in the profile
		list = slices.DeleteFunc(list, func(p performance.ProfilePlay) bool { return p.Outlier })
	}
	// Only the best plays of the skill, the ones that make its value: the maps
	// that were passed on D or barely opened are not "bad results" to work on.
	list = list[:min(performance.ProfileTop, len(list))]
	share := func(p performance.ProfilePlay) float64 { return p.Played / p.Map }
	switch sortBy {
	case "near":
		// "almost there": the plays that are mostly closed (half of the map or
		// more), the biggest part that is left first: a little push there brings
		// the most
		list = slices.DeleteFunc(list, func(p performance.ProfilePlay) bool { return share(p) < nearShare })
		slices.SortStableFunc(list, func(a, b performance.ProfilePlay) int {
			return cmp.Compare(b.Map-b.Played, a.Map-a.Played)
		})
	case "loss":
		slices.SortStableFunc(list, func(a, b performance.ProfilePlay) int {
			return cmp.Compare(b.Map-b.Played, a.Map-a.Played)
		})
	case "share":
		slices.SortStableFunc(list, func(a, b performance.ProfilePlay) int {
			return cmp.Compare(share(a), share(b))
		})
	}
	total := len(list)
	list = list[min(offset, total):]
	list = list[:min(limit, len(list))]
	type item struct {
		performance.ProfilePlay
		Share float64 `json:"share"`
		Loss  float64 `json:"loss"`
	}
	items := make([]item, len(list))
	for i, p := range list {
		items[i] = item{ProfilePlay: p, Share: share(p), Loss: p.Map - p.Played}
	}
	return ctx.JSON(fiber.Map{"skill": ctx.Params("skill"), "total": total, "offset": offset, "sort": sortBy, "plays": items})
}

// Open serves POST /api/osu/replays/:name/open: the game opens the replay.
func (h *OsuReplaysHandler) Open(ctx fiber.Ctx) error {
	err := h.replays.OpenReplay(ctx.Params("name"))
	if errors.Is(err, service.ErrReplayNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Replay not found"})
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return ctx.SendStatus(fiber.StatusNoContent)
}

// OpenBeatmap serves POST /api/osu/songs/:difficulty_id/open: the game is given
// the .osu file of the difficulty (see ReplayScanner.OpenBeatmap).
func (h *OsuReplaysHandler) OpenBeatmap(ctx fiber.Ctx) error {
	id := fiber.Params[int](ctx, "difficulty_id", 0)
	err := h.replays.OpenBeatmap(ctx, int32(id))
	if errors.Is(err, service.ErrReplayNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Beatmap not found"})
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return ctx.SendStatus(fiber.StatusNoContent)
}

// Get serves GET /api/osu/replays/:name: one replay with its curves and the
// beatmap it was played on.
func (h *OsuReplaysHandler) Get(ctx fiber.Ctx) error {
	item, err := h.replays.ReplayWithBeatmap(ctx, ctx.Params("name"))
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if item == nil {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Replay not found"})
	}
	r, err := response.NewReplayListItemResponse(*item, true)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return ctx.JSON(r)
}

// ScanStatus serves GET /api/osu/replays/scan.
func (h *OsuReplaysHandler) ScanStatus(ctx fiber.Ctx) error {
	st, err := h.replays.Status(ctx)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return ctx.JSON(response.ReplayScanStatus{
		Running:      st.Running,
		LastFiletime: st.LastFiletime,
		LastReplayAt: service.FiletimeToUnix(st.LastFiletime),
		Replays:      st.Replays,
	})
}

// Scan serves POST /api/osu/replays/scan?full=true: looks for the replays that
// are not calculated yet and waits for the end of it. Without full only the
// files newer than the last scan are looked at; with full all of them (and
// the replays that were skipped before, or calculated by an older version,
// are tried again). 409 if a scan is already running.
func (h *OsuReplaysHandler) Scan(ctx fiber.Ctx) error {
	res, err := h.replays.Scan(ctx, fiber.Query[bool](ctx, "full", false))
	switch {
	case err == nil:
		return ctx.JSON(res)
	case errors.Is(err, service.ErrScanRunning):
		return ctx.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	default:
		return ctx.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
}
