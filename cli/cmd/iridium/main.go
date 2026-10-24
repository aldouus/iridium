package main

import (
	"flag"
	"fmt"
	"os"

	"iridium/internal/config"
	"iridium/internal/ui"
	"iridium/internal/version"
)

func main() {
	demo := flag.Bool("demo", false, "use sample mail instead of Gmail")
	themeName := flag.String("theme", "", "theme name (monochrome, monochrome-light)")
	themeFile := flag.String("theme-file", "", "path to a theme JSON file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion || (flag.NArg() == 1 && flag.Arg(0) == "version") {
		fmt.Println(version.Current())
		return
	}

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
	if err := ui.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
