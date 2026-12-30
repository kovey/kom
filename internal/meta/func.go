package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
)

// Func describes one RPC method of a parsed service.
type Func struct {
	Name        string
	Struct      string
	InArgs      []*Arg
	OutArgs     []*Arg
	Comment     string
	body        reflect.Value
	OutMaxIndex int
}

// DoHtml builds the template model for this method.
func (f *Func) DoHtml(q, m, version string) *DoHtml {
	return &DoHtml{M: m, Q: q, Name: f.Name, Struct: f.Struct, InArgs: f.InArgs, OutArgs: f.OutArgs, Comment: f.Comment, Version: version, OutMaxIndex: f.OutMaxIndex}
}

// Get returns the input argument with the given name, if any.
func (f *Func) Get(argName string) *Arg {
	for _, arg := range f.InArgs {
		if arg.ArgName == argName {
			return arg
		}
	}

	return nil
}

// ParseArgs converts the string request data into typed call arguments.
func (f *Func) ParseArgs(ctx context.Context, data map[string]string) ([]any, error) {
	args := make([]any, len(f.InArgs))
	for index, arg := range f.InArgs {
		if arg.TypeName == "context.Context" {
			args[index] = ctx
			continue
		}

		value, err := parseArgValue(arg, data)
		if err != nil {
			return nil, err
		}
		args[index] = value
	}

	return args, nil
}

func parseArgValue(arg *Arg, data map[string]string) (any, error) {
	if arg.typ == nil {
		return nil, fmt.Errorf("arg[%s] has invalid type", arg.ArgName)
	}

	raw, ok := data[arg.ArgName]
	if !ok || raw == "" {
		raw = arg.Default
	}

	if arg.typ.Kind() == reflect.Pointer {
		target := reflect.New(arg.typ.Elem())
		if err := json.Unmarshal([]byte(raw), target.Interface()); err != nil {
			return nil, fmt.Errorf("arg[%s] json error: %w", arg.ArgName, err)
		}
		return target.Interface(), nil
	}

	target := reflect.New(arg.typ)
	if err := json.Unmarshal([]byte(raw), target.Interface()); err != nil {
		return nil, fmt.Errorf("arg[%s] json error: %w", arg.ArgName, err)
	}
	return target.Elem().Interface(), nil
}

// Call invokes the method with already-typed arguments.
func (f *Func) Call(args []any) (outs []*RunOutArg, err error) {
	if !f.body.IsValid() {
		return nil, fmt.Errorf("func[%s] of service[%s] has no implementation", f.Name, f.Struct)
	}

	inputs, err := buildInputs(f.body.Type(), args)
	if err != nil {
		return nil, err
	}

	defer func() {
		if rec := recover(); rec != nil {
			outs = nil
			err = fmt.Errorf("call[%s] panic: %v", f.Name, rec)
		}
	}()

	tmp := f.body.Call(inputs)
	outs = make([]*RunOutArg, len(tmp))
	for i := range tmp {
		outs[i] = buildOutArg(f.OutArgs, i, tmp[i])
	}

	return outs, nil
}

func buildInputs(typ reflect.Type, args []any) ([]reflect.Value, error) {
	if typ.NumIn() != len(args) {
		return nil, fmt.Errorf("argument count mismatch: want %d, got %d", typ.NumIn(), len(args))
	}

	inputs := make([]reflect.Value, len(args))
	for i, arg := range args {
		paramType := typ.In(i)
		if arg == nil {
			inputs[i] = reflect.Zero(paramType)
			continue
		}
		value := reflect.ValueOf(arg)
		if !value.Type().AssignableTo(paramType) {
			return nil, fmt.Errorf("argument[%d] type mismatch: want %s, got %s", i, paramType, value.Type())
		}
		inputs[i] = value
	}

	return inputs, nil
}

func buildOutArg(outArgs []*Arg, index int, value reflect.Value) *RunOutArg {
	out := &RunOutArg{ArgName: "", TypeName: "", TypePrefix: "", Value: "nil"}
	if index < len(outArgs) && outArgs[index] != nil {
		out.ArgName = outArgs[index].ArgName
		out.TypeName = outArgs[index].TypeName
		out.TypePrefix = outArgs[index].TypePrefix
	}
	if out.TypeName == "" && value.IsValid() {
		out.TypeName = value.Type().String()
	}
	if !value.IsValid() || isNilValue(value) {
		return out
	}

	val := value.Interface()
	if errVal, ok := val.(error); ok {
		val = errVal.Error()
	}
	out.Value = val
	return out
}

func isNilValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func:
		return value.IsNil()
	default:
		return false
	}
}
