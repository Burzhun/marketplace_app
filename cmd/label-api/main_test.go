package main

import (
	"testing"

	"go.uber.org/fx"
)

// TestDependencyGraph проверяет проводку целиком, не запуская конструкторы:
// обработчики v1, интерфейсы потребителя, *pgfx.DB в репозиториях и логгер
// в echox.
func TestDependencyGraph(t *testing.T) {
	t.Parallel()

	if err := fx.ValidateApp(makeApp().FX()); err != nil {
		t.Fatalf("validate application graph: %v", err)
	}
}
