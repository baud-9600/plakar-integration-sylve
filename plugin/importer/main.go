package main

import (
 "log"
 "os"
 "github.com/PlakarKorp/integration-sdk/server"
 "example.com/plakar-integration-sylve/importer"
)
func main(){
 log.SetFlags(0)
 log.SetPrefix("sylve: warning: ")
 server.EntrypointImporter(importer.NewSylveImporter, os.Args)
}
