package shared

import (
	"reflect"

	"github.com/danielgtaylor/huma/v2"
)

type OptionalParam[T any] struct {
	Value T
	IsSet bool
}

func (p OptionalParam[T]) Schema(registry huma.Registry) *huma.Schema {
	return huma.SchemaFromType(registry, reflect.TypeOf(p.Value))
}

func (p *OptionalParam[T]) Receiver() reflect.Value {
	return reflect.ValueOf(p).Elem().Field(0)
}

func (p *OptionalParam[T]) OnParamSet(isSet bool, _ any) {
	p.IsSet = isSet
}
