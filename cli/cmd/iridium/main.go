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
	flag.Usage = usage
	demo := flag.Bool("demo", false, "use sample mail instead of Gmail")
	themeName := flag.String("theme", "", "theme name (monochrome, monochrome-light)")
	themeFile := flag.String("theme-file", "", "path to a theme JSON file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	args := flag.Args()
	if len(args) > 0 && args[0] == "version" {
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: iridium version")
			os.Exit(2)
		}
		fmt.Println(version.Current())
		return
	}
	if *showVersion {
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

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, "Usage of %s:\n", os.Args[0])
	fmt.Fprintf(out, "  iridium [flags]\n")
	fmt.Fprintf(out, "  iridium version\n")
	flag.PrintDefaults()
}
