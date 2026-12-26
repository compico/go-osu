// Package replaycheck adds the "replay-check" command: it simulates a replay on
// its beatmap and prints the result next to what the game wrote down, to see
// where they differ.
//
// Without --replay it goes through all replays of the Data/r folder of the game
// that are osu!standard plays with an .osg next to them and a beatmap in the
// library. Each one where the simulation differs from the game is collected
// into the --out folder (default replay-check-out): its .osr, .osg, .osu and
// check.txt with the full report, and the folder is packed into <folder>.zip,
// ready to be sent. The command then fails; when there is no difference, it
// succeeds.
package replaycheck

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/compico/go-osu/cmd/commands"
	appcfg "github.com/compico/go-osu/internal/config"
	"github.com/compico/go-osu/internal/database"
	"github.com/compico/go-osu/internal/model"
	"github.com/compico/go-osu/internal/replaycheck"
	"github.com/compico/go-osu/internal/service"
	"github.com/urfave/cli/v3"
)

func init() {
	flags := append(appcfg.Flags(),
		&cli.StringFlag{Name: "replay", Usage: "check only this .osr and print the full report (its .osg and beatmap are found next to it and in the library)"},
		&cli.StringFlag{Name: "map", Usage: "path to the .osu file, when it is not the one of the library"},
		&cli.StringFlag{Name: "osg", Usage: "path to the .osg file, when it is not next to the replay"},
		&cli.StringFlag{Name: "osu", Usage: "the osu! folder (default: from the config, or detected)"},
		&cli.StringFlag{Name: "db", Usage: "path to the SQLite file (default: from the config)"},
		&cli.BoolFlag{Name: "verbose", Usage: "list every hit"},
		&cli.StringFlag{Name: "out", Value: "replay-check-out", Usage: "without --replay: the folder where every replay that differs from the game is collected (.osr, .osg, .osu and check.txt), and the archive <folder>.zip of it"},
		&cli.StringSliceFlag{Name: "exclude", Usage: "without --replay: a folder that was collected before (replay-check-out of an earlier run): its replays are not collected again; can be given more than once"},
		&cli.StringSliceFlag{Name: "only", Usage: "without --replay: collect only the replays whose file name starts with this (the first characters of the name are enough, and so is the name of objects.csv: 8 characters, a dash, the last 6); --limit and --exclude do not apply; can be given more than once"},
		&cli.IntFlag{Name: "limit", Value: 20, Usage: "without --replay: how many of the replays that differ are collected, the ones nearest to the game first (0: all)"},
	)

	commands.Append(&cli.Command{
		Name:  "replay-check",
		Usage: "simulate the replays of the game (all of Data/r by default, up to the first difference) and compare them with the .osr and the .osg",
		Flags: flags,
		Action: func(ctx context.Context, c *cli.Command) error {
			return run(ctx, c)
		},
	})
}

func run(ctx context.Context, c *cli.Command) error {
	cfg, err := appcfg.Load(c)
	if err != nil {
		return err
	}
	if p := c.String("db"); p != "" {
		cfg.Database.Path = p
	}
	gameCfg := cfg.Osu.Path
	if p := c.String("osu"); p != "" {
		gameCfg = p
	}
	game, err := service.ResolveGamePath(gameCfg)
	if err != nil {
		return fmt.Errorf("replay-check: the osu! folder: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	db, err := database.New(&cfg.Database, logger)
	if err != nil {
		return err
	}
	defer db.Close()

	lookup := func(md5 string) (string, bool, error) {
		hash, err := model.ParseMD5Hash(md5)
		if err != nil {
			return "", false, nil // not a replay name of the game
		}
		var row struct {
			Folder string `db:"folder_name"`
			File   string `db:"name_of_the_osu_file"`
		}
		err = db.GetContext(ctx, &row, `SELECT folder_name, name_of_the_osu_file FROM beatmaps WHERE md5_hash = ?`, hash)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("replay-check: look up the beatmap: %w", err)
		}
		return filepath.Join(game, "Songs", row.Folder, row.File), true, nil
	}

	dataR := filepath.Join(game, "Data", "r")
	var opts replaycheck.Options
	if r := c.String("replay"); r == "" {
		if c.String("map") != "" || c.String("osg") != "" {
			return errors.New("replay-check: --map and --osg need --replay")
		}
		return checkAll(dataR, lookup, c.String("out"), c.Int("limit"), c.StringSlice("exclude"), c.StringSlice("only"))
	} else {
		opts.Replay = r
		base := r[:len(r)-len(filepath.Ext(r))]
		opts.OSG = base + ".osg"
		if _, err := os.Stat(opts.OSG); err != nil {
			opts.OSG = ""
		}
		if m, ok, err := lookup(replaycheck.MD5OfName(r)); err != nil {
			return err
		} else if ok {
			opts.Map = m
		}
	}
	if p := c.String("map"); p != "" {
		opts.Map = p
	}
	if p := c.String("osg"); p != "" {
		opts.OSG = p
	}
	if opts.Map == "" {
		return fmt.Errorf("replay-check: the beatmap of %s is not in the library, pass --map", opts.Replay)
	}
	opts.Verbose = c.Bool("verbose")

	printHeader(opts)
	return replaycheck.Run(opts, os.Stdout)
}

func printHeader(opts replaycheck.Options) {
	fmt.Printf("replay %s\nmap    %s\n", opts.Replay, opts.Map)
	if opts.OSG != "" {
		fmt.Printf("osg    %s\n", opts.OSG)
	}
	fmt.Println()
}

// isTerminal tells whether f is a terminal, where a progress bar can be redrawn.
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// result is what checkAll found out about one replay that differs from the game
// or cannot be checked.
type result struct {
	opts   replaycheck.Options
	diffs  []string
	size   int // the distance from the game, see replaycheck.Verdict
	rows   []replaycheck.ObjRow
	near   []replaycheck.ObjRow
	failed bool // it could not be checked, diffs has the error
}

// checkAll checks every replay of dataR and collects the ones that differ from
// the game into outDir (see replaycheck.Collect), and outDir into outDir.zip.
//
// A replay that is a few objects away from the game is the best one to find the
// cause of a difference by, and the ones that are far off are mostly one and the
// same problem many times. So only the limit nearest ones are collected (all
// when limit is 0), and from the ones that could not be checked one for every
// kind of error. summary.txt in outDir lists all that differ (* collected, - collected before and
// given with --exclude).
func checkAll(dataR string, lookup replaycheck.Lookup, outDir string, limit int, excludeDirs, only []string) error {
	tty := isTerminal(os.Stderr)

	scan := replaycheck.NewProgress(os.Stderr, tty, "scan")
	list, left, err := replaycheck.Candidates(dataR, lookup, func(done, total int) { scan.Update(done, total, "") })
	scan.Done()
	if err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	fmt.Fprintf(os.Stderr, "%d replays to check (%d of Data/r are not checkable: no .osg, no beatmap in the library or not osu!standard)\n", len(list), left)

	bar := replaycheck.NewProgress(os.Stderr, tty, "check")
	var ok, skipped int
	var found []result
	for i, o := range list {
		bar.Update(i, len(list), fmt.Sprintf("ok %d, skipped %d, differ %d | %s", ok, skipped, len(found), filepath.Base(o.Replay)))
		v, err := replaycheck.Check(o)
		switch {
		case err != nil:
			found = append(found, result{opts: o, diffs: []string{"ERROR: " + err.Error()}, failed: true})
		case v.Skipped != "":
			skipped++
		case len(v.Diffs) == 0:
			ok++
		default:
			found = append(found, result{opts: o, diffs: v.Diffs, size: v.Size, rows: v.Rows, near: v.Near})
		}
	}
	bar.Update(len(list), len(list), fmt.Sprintf("ok %d, skipped %d, differ %d", ok, skipped, len(found)))
	bar.Done()

	var failed int
	for _, r := range found {
		if r.failed {
			failed++
		}
	}
	fmt.Printf("checked %d replays: %d match the game, %d differ, %d could not be checked, %d skipped (another version of the map)\n",
		ok+len(found)+skipped, ok, len(found)-failed, failed, skipped)
	if len(found) == 0 {
		return nil
	}

	st := replaycheck.NewStats(ok, found2stats(found))
	fmt.Print(st.String())

	sort.SliceStable(found, func(i, j int) bool {
		if found[i].failed != found[j].failed {
			return !found[i].failed
		}
		return found[i].size < found[j].size
	})
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	summary, err := os.Create(filepath.Join(outDir, "summary.txt"))
	if err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	defer summary.Close()
	fmt.Fprintln(summary, "replays that differ from the game, the nearest first; * marks the collected ones")

	exclude := map[string]bool{}
	for _, dir := range excludeDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("replay-check: --exclude: %w", err)
		}
		for _, e := range entries {
			if e.IsDir() {
				exclude[e.Name()] = true
			}
		}
	}
	items := make([]replaycheck.Item, len(found))
	for i, r := range found {
		name := strings.TrimSuffix(filepath.Base(r.opts.Replay), filepath.Ext(r.opts.Replay))
		items[i] = replaycheck.Item{
			Name:    name,
			Failed:  r.failed,
			ErrKind: strings.ReplaceAll(strings.Join(r.diffs, ";"), filepath.Base(r.opts.Replay), ""),
		}
	}
	take := replaycheck.Select(items, limit, exclude)
	if len(only) > 0 {
		// the replays that are asked for by name, whatever their distance from the game
		take = make([]bool, len(items))
		for i, it := range items {
			for _, prefix := range only {
				if matchOnly(it.Name, prefix) {
					take[i] = true
				}
			}
		}
	}

	var collected int
	for i, r := range found {
		mark := " "
		switch {
		case take[i]:
			mark = "*"
			collected++
			if _, err := replaycheck.Collect(r.opts, outDir, r.diffs); err != nil {
				return fmt.Errorf("replay-check: collect %s: %w", filepath.Base(r.opts.Replay), err)
			}
		case exclude[items[i].Name]:
			mark = "-"
		}
		fmt.Fprintf(summary, "%s %s size %d: %s\n", mark, filepath.Base(r.opts.Replay), r.size, strings.Join(r.diffs, "; "))
	}
	if err := summary.Close(); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}

	if err := writeObjects(outDir, "objects.csv", found, func(r result) []replaycheck.ObjRow { return r.rows }); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	if err := writeObjects(outDir, "tails.csv", found, func(r result) []replaycheck.ObjRow { return r.near }); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "stats.txt"), []byte(buildStamp()+st.String()), 0o644); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}

	zipPath := filepath.Clean(outDir) + ".zip"
	if err := replaycheck.Zip(outDir, zipPath); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	fmt.Printf("collected %d of %d in %s and %s; the list of all is in summary.txt there\n", collected, len(found), outDir, zipPath)
	return fmt.Errorf("replay-check: the simulation differs from the game on %d replays", len(found))
}

func found2stats(found []result) []replaycheck.StatItem {
	out := make([]replaycheck.StatItem, 0, len(found))
	for _, r := range found {
		out = append(out, replaycheck.StatItem{Size: r.size, Diffs: r.diffs, Failed: r.failed, Rows: r.rows})
	}
	return out
}

// writeObjects writes objects.csv (and tails.csv, the controls for the end of a slider): every object of every replay (that is not
// far from the game) whose result differs from the one of the game, with what
// the simulation found out about it. It is small, unlike the replays.
func writeObjects(outDir, file string, found []result, pick func(result) []replaycheck.ObjRow) error {
	f, err := os.Create(filepath.Join(outDir, file))
	if err != nil {
		return err
	}
	defer f.Close()
	header := true
	for _, r := range found {
		if len(pick(r)) == 0 {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(r.opts.Replay), filepath.Ext(r.opts.Replay))
		// <md5 of the map>-<time>: the first replays of one map share the md5,
		// so the end of the time is needed to tell them apart.
		if i := strings.LastIndex(name, "-"); i > 8 {
			tail := name[i+1:]
			if len(tail) > 6 {
				tail = tail[len(tail)-6:]
			}
			name = name[:8] + "-" + tail
		} else if len(name) > 8 {
			name = name[:8]
		}
		rows := make([]replaycheck.ObjRow, len(pick(r)))
		copy(rows, pick(r))
		for i := range rows {
			rows[i].Replay = name
		}
		if err := replaycheck.WriteRows(f, rows, header); err != nil {
			return err
		}
		header = false
	}
	return nil
}

// buildStamp is the first line of stats.txt: which commit the binary was built from, so
// that it is clear which version of the simulation produced the numbers.
func buildStamp() string {
	rev, modified := "unknown", ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
				if len(rev) > 9 {
					rev = rev[:9]
				}
			case "vcs.modified":
				if s.Value == "true" {
					modified = " (there are uncommitted changes)"
				}
			}
		}
	}
	return "build " + rev + modified + "\n"
}

// matchOnly tells whether the name of a replay is the one that --only means: the start
// of the name, or the "first8-last6" of the replay column of objects.csv.
func matchOnly(name, want string) bool {
	if want == "" {
		return false
	}
	if strings.HasPrefix(name, want) {
		return true
	}
	if i := strings.Index(want, "-"); i > 0 {
		return strings.HasPrefix(name, want[:i]) && strings.HasSuffix(name, want[i+1:])
	}
	return false
}
