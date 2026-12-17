package main

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/fonts/Newsreader-Medium.ttf
var fontNewsreaderMedium []byte

//go:embed assets/fonts/LibreFranklin-Regular.ttf
var fontLibreFranklinRegular []byte

//go:embed assets/fonts/LibreFranklin-Medium.ttf
var fontLibreFranklinMedium []byte

//go:embed assets/fonts/LibreFranklin-SemiBold.ttf
var fontLibreFranklinSemiBold []byte

// displayFont and bodyFont are family lists: the bundled Latin faces first,
// then the Windows CJK fallbacks from HANDOFF.md. When a bundled face cannot
// be registered, they fall back to the system faces alone.
var (
	displayFont = "SimSun"
	bodyFont    = "Microsoft YaHei"
)

func init() {
	if err := ui.RegisterFont(fontNewsreaderMedium, "Newsreader"); err == nil {
		displayFont = "Newsreader, SimSun"
	} else {
		log.Printf("register Newsreader font: %v", err)
	}
	if err := ui.RegisterFont(fontLibreFranklinRegular, "Libre Franklin"); err == nil {
		if err := ui.RegisterFont(fontLibreFranklinMedium, "Libre Franklin"); err != nil {
			log.Printf("register Libre Franklin Medium: %v", err)
		}
		if err := ui.RegisterFont(fontLibreFranklinSemiBold, "Libre Franklin"); err != nil {
			log.Printf("register Libre Franklin SemiBold: %v", err)
		}
		bodyFont = "Libre Franklin, Microsoft YaHei"
	} else {
		log.Printf("register Libre Franklin font: %v", err)
	}
}
