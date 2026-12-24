package order

import (
	"github.com/uchaloop/utilfx"
	"go.uber.org/fx"
)

var Module = fx.Module(
	"order",
	fx.Provide(makeRepo, utilfx.Bind[Repository, *repo], fx.Private),
	fx.Provide(makeService),
)
