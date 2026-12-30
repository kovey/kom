package meta

import "reflect"

// Arg describes one input or output argument of a service method.
type Arg struct {
	TypeName   string
	ArgName    string
	TypePrefix string
	typ        reflect.Type
	Default    string
}

// Val returns a fresh unmarshal target for this argument type.
func (a *Arg) Val() any {
	if a.typ == nil {
		return nil
	}
	if a.typ.Kind() == reflect.Pointer {
		return reflect.New(a.typ.Elem()).Interface()
	}

	return reflect.New(a.typ).Interface()
}

// RunOutArg is the JSON representation of one method return value.
type RunOutArg struct {
	ArgName    string `json:"arg_name"`
	TypeName   string `json:"type_name"`
	TypePrefix string `json:"type_prefix"`
	Value      any    `json:"value"`
}
