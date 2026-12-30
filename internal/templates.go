package internal

import (
	"html/template"

	"github.com/kovey/kom/internal/html"
)

var (
	indexTpl     = template.Must(template.New("index").Parse(html.Index_Html))
	listTpl      = template.Must(template.New("list").Parse(html.List_Html))
	interfaceTpl = template.Must(template.New("interface").Parse(html.Interface_Html))
)
