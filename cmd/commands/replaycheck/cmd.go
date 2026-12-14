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
		&cli.IntFlag{Name: "limit", Usage: "without --replay: stop after this many differing replays (0: go through all)"},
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
		return checkAll(dataR, lookup, c.String("out"), c.Int("limit"))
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

// checkAll checks every replay of dataR. Each one that differs from the game is
// collected into outDir (see replaycheck.Collect), and at the end outDir is
// also packed into outDir.zip. It stops after limit differing replays when
// limit is above zero.
func checkAll(dataR string, lookup replaycheck.Lookup, outDir string, limit int) error {
	tty := isTerminal(os.Stderr)

	scan := replaycheck.NewProgress(os.Stderr, tty, "scan")
	list, left, err := replaycheck.Candidates(dataR, lookup, func(done, total int) { scan.Update(done, total, "") })
	scan.Done()
	if err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	fmt.Fprintf(os.Stderr, "%d replays to check (%d of Data/r are not checkable: no .osg, no beatmap in the library or not osu!standard)\n", len(list), left)

	bar := replaycheck.NewProgress(os.Stderr, tty, "check")
	var ok, skipped, differ, failed int
	for i, o := range list {
		bar.Update(i, len(list), fmt.Sprintf("ok %d, skipped %d, differ %d | %s", ok, skipped, differ, filepath.Base(o.Replay)))
		v, err := replaycheck.Check(o)
		if err != nil {
			// A replay that cannot be checked is collected too, with the
			// error in check.txt.
			v = replaycheck.Verdict{Diffs: []string{"ERROR: " + err.Error()}}
		}
		switch {
		case v.Skipped != "":
			skipped++
		case len(v.Diffs) == 0:
			ok++
		default:
			differ++
			if err != nil {
				failed++
			}
			dir, err := replaycheck.Collect(o, outDir, v.Diffs)
			if err != nil {
				bar.Done()
				return fmt.Errorf("replay-check: collect %s: %w", filepath.Base(o.Replay), err)
			}
			bar.Done()
			fmt.Printf("DIFF %s (%d of %d) -> %s\n", filepath.Base(o.Replay), i+1, len(list), dir)
			for _, d := range v.Diffs {
				fmt.Println("  " + d)
			}
		}
		if limit > 0 && differ >= limit {
			break
		}
	}
	bar.Update(len(list), len(list), fmt.Sprintf("ok %d, skipped %d, differ %d", ok, skipped, differ))
	bar.Done()
	fmt.Printf("checked %d replays: %d match the game, %d differ (%d of them could not be checked, the error is in check.txt), %d skipped (another version of the map)\n", ok+differ+skipped, ok, differ, failed, skipped)
	if differ == 0 {
		return nil
	}
	zipPath := filepath.Clean(outDir) + ".zip"
	if err := replaycheck.Zip(outDir, zipPath); err != nil {
		return fmt.Errorf("replay-check: %w", err)
	}
	fmt.Printf("the replays that differ are in %s and in %s\n", outDir, zipPath)
	return fmt.Errorf("replay-check: the simulation differs from the game on %d replays", differ)
}
