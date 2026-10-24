package main

import (
	"flag"
	"fmt"
	"os"

	"iridium/internal/config"
	"iridium/internal/ui"
)

func main() {
	demo := flag.Bool("demo", false, "use sample mail instead of Gmail")
	themeName := flag.String("theme", "", "theme name (monochrome, monochrome-light)")
	themeFile := flag.String("theme-file", "", "path to a theme JSON file")
	noColor := flag.Bool("no-color", false, "disable color (also honors NO_COLOR)")
	flag.Parse()

	cfg := config.Load()
	if *demo {
		cfg.Demo = true
	}
	if *themeName != "" {
		cfg.Theme = *themeName
	}
	if *themeFile != "" {
		cfg.ThemeFile = *themeFile
	}
	if *noColor {
		_ = os.Setenv("NO_COLOR", "1")
	}
	if err := ui.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
