package store

import (
	"github.com/uchaloop/utilfx"
	"go.uber.org/fx"
)

var Module = fx.Module(
	"store",
	fx.Provide(makeRepo, utilfx.Bind[Repository, *repo], fx.Private),
	fx.Provide(makeService),
)
