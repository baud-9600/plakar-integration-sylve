package main

import (
 "log"
 "os"
 "github.com/PlakarKorp/integration-sdk/server"
 "example.com/plakar-integration-sylve/exporter"
)
func main(){
 log.SetFlags(0)
 log.SetPrefix("sylve: warning: ")
 server.EntrypointExporter(exporter.NewSylveExporter, os.Args)
}
