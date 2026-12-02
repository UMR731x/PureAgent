package main

import (
	"log"

	"pureagent/internal/androidapp"
)

func main() {
	if err := androidapp.Run(); err != nil {
		log.Print(err)
	}
}
