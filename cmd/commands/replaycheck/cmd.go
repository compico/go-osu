// Package replaycheck adds the "replay-check" command: it simulates a replay on
// its beatmap and prints the result next to what the game wrote down, to see
// where they differ.
package replaycheck

import (
	"context"
	"os"

	"github.com/compico/go-osu/cmd/commands"
	"github.com/compico/go-osu/internal/replaycheck"
	"github.com/urfave/cli/v3"
)

func init() {
	commands.Append(&cli.Command{
		Name:  "replay-check",
		Usage: "simulate a replay on its beatmap and compare it with the .osr and the .osg of the game",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "replay", Required: true, Usage: "path to the .osr file (Data/r)"},
			&cli.StringFlag{Name: "map", Required: true, Usage: "path to the .osu file of the beatmap"},
			&cli.StringFlag{Name: "osg", Usage: "path to the .osg file next to the replay"},
			&cli.BoolFlag{Name: "verbose", Usage: "list every hit"},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			return replaycheck.Run(replaycheck.Options{
				Replay:  c.String("replay"),
				Map:     c.String("map"),
				OSG:     c.String("osg"),
				Verbose: c.Bool("verbose"),
			}, os.Stdout)
		},
	})
}
