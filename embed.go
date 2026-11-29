package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed public
var arquivosWeb embed.FS

// interfaceWeb serve a página embutida no binário.
func interfaceWeb() (http.Handler, error) {
	sub, err := fs.Sub(arquivosWeb, "public")
	if err != nil {
		return nil, err
	}
	return http.FileServer(http.FS(sub)), nil
}
