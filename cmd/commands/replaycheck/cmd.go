// Package replaycheck adds the "replay-check" command: it simulates a replay on
// its beatmap and prints the result next to what the game wrote down, to see
// where they differ.
//
// Without flags it goes through all replays of the Data/r folder of the game
// that are osu!standard plays with an .osg next to them and a beatmap in the
// library, until the simulation differs from the game on one of them: that one
// is reported in full and the command fails. When there is no difference, it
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
		&cli.StringSliceFlag{Name: "skip", Usage: "do not check the replays whose file name contains this text (for known differences; can be repeated or comma-separated)"},
		&cli.BoolFlag{Name: "verbose", Usage: "list every hit"},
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
		return checkAll(dataR, lookup, c.StringSlice("skip"), c.Bool("verbose"))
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

// skipped tells whether the replay is named in skip.
func skipped(name string, skip []string) bool {
	for _, s := range skip {
		if s != "" && strings.Contains(name, s) {
			return true
		}
	}
	return false
}

// checkAll checks every replay of dataR, except those named in skip, and stops
// at the first difference.
func checkAll(dataR string, lookup replaycheck.Lookup, skip []string, verbose bool) error {
	tty := isTerminal(os.Stderr)

	scan := replaycheck.NewProgress(os.Stderr, tty, "scan")
	list, left, err := replaycheck.Candidates(dataR, lookup, func(done, total int) { scan.Update(done, total, "") })
	scan.Done()
	if err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	fmt.Fprintf(os.Stderr, "%d replays to check (%d of Data/r are not checkable: no .osg, no beatmap in the library or not osu!standard)\n", len(list), left)

	bar := replaycheck.NewProgress(os.Stderr, tty, "check")
	var ok, skippedN, known int
	for i, o := range list {
		bar.Update(i, len(list), fmt.Sprintf("ok %d, skipped %d | %s", ok, skippedN+known, filepath.Base(o.Replay)))
		if skipped(filepath.Base(o.Replay), skip) {
			known++
			continue
		}
		v, err := replaycheck.Check(o)
		if err != nil {
			bar.Done()
			return fmt.Errorf("replay-check: %s: %w", filepath.Base(o.Replay), err)
		}
		switch {
		case v.Skipped != "":
			skippedN++
		case len(v.Diffs) == 0:
			ok++
		default:
			bar.Done()
			fmt.Printf("DIFF %s (%d of %d)\n", filepath.Base(o.Replay), i+1, len(list))
			for _, d := range v.Diffs {
				fmt.Println("  " + d)
			}
			fmt.Println()
			o.Verbose = verbose
			printHeader(o)
			if err := replaycheck.Run(o, os.Stdout); err != nil {
				return err
			}
			return fmt.Errorf("replay-check: the simulation differs from the game on %s (%d replays were fine before it)", filepath.Base(o.Replay), ok)
		}
	}
	bar.Update(len(list), len(list), fmt.Sprintf("ok %d, skipped %d", ok, skippedN+known))
	bar.Done()
	fmt.Printf("checked %d replays: %d match the game, %d skipped (maps with spinners or another version of the map), %d left out by --skip\n", len(list), ok, skippedN, known)
	return nil
}
