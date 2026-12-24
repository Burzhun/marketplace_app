package v1

import (
	"efiro-api/internal/card1688"
	"efiro-api/internal/label"
	"efiro-api/internal/media"
	"efiro-api/internal/order"
	"efiro-api/internal/ozoncard"
	"efiro-api/internal/store"

	"github.com/uchaloop/utilfx"
	"go.uber.org/fx"
)

// FxModule даёт обработчики v1. Сервисы домена приходят через интерфейсы
// потребителя: транспорт видит только те методы, которые вызывает.
var FxModule = fx.Module(
	"v1",

	fx.Provide(
		fx.Private,

		utilfx.Bind[LabelService, *label.Service],
		utilfx.Bind[OzonCardService, *ozoncard.Service],
		utilfx.Bind[Card1688Service, *card1688.Service],
		utilfx.Bind[MediaService, *media.Service],
		utilfx.Bind[OrderService, *order.Service],
		utilfx.Bind[StoreService, *store.Service],
	),

	fx.Provide(MakeOzonCardHandler, MakeLabelHandler, MakeMediaHandler, MakeCard1688Handler, MakeOrderHandler, MakeStoreHandler),
)
