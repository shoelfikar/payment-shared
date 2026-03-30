// Command dev-certs writes development certificates to a folder. It keeps the
// ones that are there while they are valid, so running services still match.
//
//	dev-certs <folder> <service>...
package main

import (
	"log"
	"os"

	"github.com/shoelfikar/payment-shared/kit/devcert"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: dev-certs <folder> <service>...")
	}
	dir, services := os.Args[1], os.Args[2:]
	err := devcert.Check(dir, services...)
	if err == nil {
		log.Print("certificates are still valid")
		return
	}
	log.Printf("making new certificates: %v", err)
	if err := devcert.Write(dir, services...); err != nil {
		log.Fatal(err)
	}
	log.Print("restart every running service, because the old certificates no longer match")
}
