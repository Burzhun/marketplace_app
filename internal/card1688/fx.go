package card1688

import (
	"github.com/uchaloop/utilfx"
	"go.uber.org/fx"
)

var Module = fx.Module(
	"card1688",
	fx.Provide(makeRepo, utilfx.Bind[Repository, *repo], fx.Private),
	fx.Provide(makeService),
)
