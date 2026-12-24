package http

import (
	v1 "efiro-api/api/http/v1"

	"go.uber.org/fx"
)

// FxModule даёт HTTP-транспорт и владеет жизненным циклом серверов.
var FxModule = fx.Module(
	"http",

	v1.FxModule,

	fx.Provide(
		fx.Private,

		func(cfg Config) *v1.LoginHandler {
			return v1.MakeLoginHandler(cfg.AllowedLoginTokens())
		},
		makeRouter,
		makeServer,
	),

	fx.Invoke(runServer),
)
