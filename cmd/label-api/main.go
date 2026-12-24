package main

import (
	httpapi "efiro-api/api/http"
	"efiro-api/internal/card1688"
	"efiro-api/internal/label"
	"efiro-api/internal/media"
	"efiro-api/internal/order"
	"efiro-api/internal/ozoncard"
	"efiro-api/internal/store"

	"github.com/uchaloop/confx"
	"github.com/uchaloop/pgfx"
	"github.com/uchaloop/zslogfx"
)

func main() {
	makeApp().Run()
}

func makeApp() *confx.App {
	return confx.New(
		confx.Provide[zslogfx.Config]("log"),
		confx.Provide[pgfx.Config]("postgres"),
		confx.Provide[httpapi.Config]("http"),

		confx.Runtime(
			zslogfx.Module(),
			pgfx.Module,
		),
		confx.Runtime(
			httpapi.FxModule,
			label.FxModule,
			card1688.Module,
			ozoncard.Module,
			order.Module,
			store.Module,
			media.FxModule,
		),
	)
}
