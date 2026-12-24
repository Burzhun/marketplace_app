package label

import "go.uber.org/fx"

var FxModule = fx.Module(
	"label",

	fx.Provide(
		fx.Private,

		fx.Annotate(
			makeRepo,
			fx.As(new(Repository)),
		),
	),

	fx.Provide(MakeService),
)
