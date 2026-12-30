package meta

import (
	"fmt"
	"reflect"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc"
)

// ServiceInterface is implemented by generated gRPC service implementations.
type ServiceInterface interface {
	Desc() *grpc.ServiceDesc
}

// Struct is the reflected description of a registered service.
type Struct struct {
	Name     string
	Short    string
	Comment  string
	Funcs    []*Func
	srvValue reflect.Value
}

// NewStruct reflects a service implementation into a Struct.
func NewStruct(srv ServiceInterface) *Struct {
	if srv == nil {
		return &Struct{}
	}
	desc := srv.Desc()
	if desc == nil {
		return &Struct{}
	}

	return _parse(srv, desc)
}

// Get returns the method with the given name, if any.
func (s *Struct) Get(funcName string) *Func {
	for _, fn := range s.Funcs {
		if fn.Name == funcName {
			return fn
		}
	}

	return nil
}

// Call invokes a method by name with typed arguments.
func (s *Struct) Call(funcName string, args []any) ([]*RunOutArg, error) {
	for _, fn := range s.Funcs {
		if fn.Name == funcName {
			return fn.Call(args)
		}
	}

	return nil, fmt.Errorf("method[%s] not found", funcName)
}

func _parse(srv ServiceInterface, desc *grpc.ServiceDesc) *Struct {
	s := &Struct{
		Name:     desc.ServiceName,
		Funcs:    make([]*Func, len(desc.Methods)),
		srvValue: reflect.ValueOf(srv),
	}
	if s.Name != "" {
		r, _ := utf8.DecodeRuneInString(s.Name)
		s.Short = string(unicode.ToLower(r))
	}
	for i, m := range desc.Methods {
		s.Funcs[i] = &Func{Name: m.MethodName, Struct: desc.ServiceName}
	}

	vType := reflect.TypeOf(srv)
	for i := 0; i < vType.NumMethod(); i++ {
		fn := vType.Method(i)
		fnInfo := s.Get(fn.Name)
		if fnInfo == nil {
			continue
		}

		body := s.srvValue.MethodByName(fn.Name)
		if !body.IsValid() {
			continue
		}
		fnInfo.body = body
		parseFuncArgs(fn.Type, fnInfo)
	}

	return s
}

func parseFuncArgs(typ reflect.Type, fnInfo *Func) {
	for j := 1; j < typ.NumIn(); j++ {
		fnInfo.InArgs = append(fnInfo.InArgs, _parseArg(typ.In(j), j, true))
	}
	for j := 0; j < typ.NumOut(); j++ {
		fnInfo.OutArgs = append(fnInfo.OutArgs, _parseArg(typ.Out(j), j, false))
	}
	fnInfo.OutMaxIndex = len(fnInfo.OutArgs) - 1
}

func _parseArg(typ reflect.Type, index int, in bool) *Arg {
	a := &Arg{
		TypeName: typ.String(),
		ArgName:  fmt.Sprintf("arg%d", index),
		typ:      typ,
		Default:  defaultFor(typ),
	}
	if !in {
		a.ArgName = ""
	}

	switch typ.Kind() {
	case reflect.Array, reflect.Slice:
		a.TypePrefix = "[]"
		a.TypeName = typ.Elem().String()
		a.Default = "[]"
	case reflect.Map:
		a.TypePrefix = fmt.Sprintf("map[%s]", typ.Key().String())
		a.TypeName = typ.Elem().String()
		a.Default = "{}"
	}

	return a
}

func defaultFor(typ reflect.Type) string {
	if typ == nil {
		return "null"
	}
	switch typ.Kind() {
	case reflect.String:
		return `""`
	case reflect.Bool:
		return "false"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "0"
	case reflect.Slice, reflect.Array:
		return "[]"
	case reflect.Map, reflect.Struct, reflect.Pointer:
		return "{}"
	case reflect.Interface:
		return "null"
	default:
		return "null"
	}
}

// FirstUpper upper-cases the first rune of s.
func FirstUpper(s string) string {
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// FirstLower lower-cases the first rune of s.
func FirstLower(s string) string {
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}
