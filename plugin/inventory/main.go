package main

import (
 "log"
 "os"
 "github.com/PlakarKorp/integration-sdk/server"
 "example.com/plakar-integration-sylve/inventory"
)

func main() {
 log.SetFlags(0)
 log.SetPrefix("sylve: warning: ")
 server.EntrypointInventory(inventory.NewSylveInventory, os.Args)
}
