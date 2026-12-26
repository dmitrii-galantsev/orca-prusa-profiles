package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/bwees/orca-prusa-profiles/internal/controller/cli"
	"github.com/bwees/orca-prusa-profiles/internal/repository/bundleconfig"
	"github.com/bwees/orca-prusa-profiles/internal/repository/orcatree"
	"github.com/bwees/orca-prusa-profiles/internal/repository/profiletree"
	"github.com/bwees/orca-prusa-profiles/internal/repository/prusaini"
	"github.com/bwees/orca-prusa-profiles/internal/repository/prusayaml"
	"github.com/bwees/orca-prusa-profiles/internal/repository/report"
	"github.com/bwees/orca-prusa-profiles/internal/service/compare"
	"github.com/bwees/orca-prusa-profiles/internal/service/convert"
	"github.com/bwees/orca-prusa-profiles/internal/service/treesync"
	"github.com/bwees/orca-prusa-profiles/internal/service/verify"
	"go.uber.org/fx"
)

func main() {
	var controller *cli.Controller
	app := fx.New(
		fx.NopLogger,
		fx.Provide(
			bundleconfig.New,
			orcatree.New,
			profiletree.New,
			fx.Annotate(prusaini.New, fx.As(new(cli.BundleReader)), fx.ResultTags(`group:"readers"`)),
			fx.Annotate(prusayaml.New, fx.As(new(cli.BundleReader)), fx.ResultTags(`group:"readers"`)),
			report.New,
			convert.New,
			compare.New,
			treesync.New,
			verify.New,
			fx.Annotate(cli.New, fx.ParamTags(`group:"readers"`)),
		),
		fx.Populate(&controller),
	)
	if err := app.Err(); err != nil {
		exit(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := controller.Run(ctx, os.Args[1:]); err != nil {
		exit(err)
	}
}

func exit(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
