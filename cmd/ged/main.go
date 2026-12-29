// Command ged is a small, fast terminal code editor.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/app"
	"github.com/arif-rachim/ged/internal/bundle"
	"github.com/arif-rachim/ged/internal/clip"
	"github.com/arif-rachim/ged/internal/config"
)

var version = "dev"

func main() {
	keytest := flag.Bool("keytest", false, "print decoded key events (debug terminal key support)")
	checkServers := flag.Bool("check-servers", false, "list language servers found on PATH")
	showVersion := flag.Bool("version", false, "print the version")
	root := flag.String("root", "", "project root (default: current directory)")
	cfgPath := flag.String("config", config.Path(), "config file")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: ged [flags] [folder | path[:line[:col]] ...]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("ged", version)
		if bundle.Present() {
			fmt.Println("bundled:")
			for _, l := range strings.Split(bundle.Manifest(), "\n") {
				fmt.Println("  " + l)
			}
		}
		return
	}
	// A full build carries Python, Node.js and language servers.
	if _, err := bundle.Setup(config.DataDir(), func() {
		fmt.Fprintln(os.Stderr, "ged: unpacking the bundled Python, Node.js and language servers (first start only)…")
	}); err != nil {
		fmt.Fprintln(os.Stderr, "ged:", err)
	}
	cfg, cfgErr := config.Load(*cfgPath)
	if *keytest {
		if err := runKeytest(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *checkServers {
		app.CheckServers(os.Stdout, cfg)
		return
	}

	args := flag.Args()
	if *root == "" && len(args) == 1 {
		// "ged ~/code/app" opens the folder as the project.
		if fi, err := os.Stat(args[0]); err == nil && fi.IsDir() {
			*root, args = args[0], nil
		}
	}
	var files []app.OpenRequest
	for _, a := range args {
		files = append(files, parseFileArg(a))
	}
	w := app.NewWindow(app.Options{Root: *root, Config: cfg, Files: files, Clipboard: clip.System{}})
	if cfgErr != nil {
		w.Model().ReportError("config: " + cfgErr.Error())
	}
	p := tea.NewProgram(w)
	w.SetSender(p.Send)
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// parseFileArg splits "src/app.tsx:42:7" into path, line and column. A
// suffix that is not a number stays part of the path.
func parseFileArg(a string) app.OpenRequest {
	req := app.OpenRequest{Path: a}
	parts := strings.Split(a, ":")
	nums := []int{}
	for len(parts) > 1 && len(nums) < 2 {
		n, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil {
			break
		}
		nums = append([]int{n}, nums...)
		parts = parts[:len(parts)-1]
	}
	if len(nums) == 0 {
		return req
	}
	if _, err := os.Stat(a); err == nil {
		return req // a real file whose name ends in :N
	}
	req.Path = strings.Join(parts, ":")
	req.Line = nums[0]
	if len(nums) > 1 {
		req.Col = nums[1]
	}
	return req
}
