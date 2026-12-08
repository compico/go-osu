// Package replaycheck adds the "replay-check" command: it simulates a replay on
// its beatmap and prints the result next to what the game wrote down, to see
// where they differ.
//
// Without flags it takes a random replay of the Data/r folder of the game that
// has an .osg next to it and a beatmap in the library.
package replaycheck

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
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
		&cli.StringFlag{Name: "replay", Usage: "check this .osr instead of a random one (its .osg and beatmap are found next to it and in the library)"},
		&cli.StringFlag{Name: "map", Usage: "path to the .osu file, when it is not the one of the library"},
		&cli.StringFlag{Name: "osg", Usage: "path to the .osg file, when it is not next to the replay"},
		&cli.StringFlag{Name: "osu", Usage: "the osu! folder (default: from the config, or detected)"},
		&cli.StringFlag{Name: "db", Usage: "path to the SQLite file (default: from the config)"},
		&cli.BoolFlag{Name: "verbose", Usage: "list every hit"},
	)

	commands.Append(&cli.Command{
		Name:  "replay-check",
		Usage: "simulate a replay (a random one by default) on its beatmap and compare it with the .osr and the .osg of the game",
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
	if r := c.String("replay"); r != "" {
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
	} else if opts, err = replaycheck.Pick(dataR, lookup, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))); err != nil {
		return fmt.Errorf("replay-check: %w", err)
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

	fmt.Printf("replay %s\nmap    %s\n", opts.Replay, opts.Map)
	if opts.OSG != "" {
		fmt.Printf("osg    %s\n", opts.OSG)
	}
	fmt.Println()
	return replaycheck.Run(opts, os.Stdout)
}
