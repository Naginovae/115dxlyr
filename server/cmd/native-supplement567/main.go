package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"flag"
	"fmt"
	"os"
)

func main() {
	path := flag.String("pvf", "", "path to your own matching full Script.inner.pvf")
	out := flag.String("out", "", "private local supplement output directory")
	flag.Parse()
	if *path == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	a, e := pvf.LoadArchive(pvf.Options{Path: *path, MaxBytes: 2 * 1024 * 1024 * 1024})
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	defer a.Close()
	if e = catalog.ExportNativeSupplements567(a, *out); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	fmt.Println("Local validated supplements generated; keep this output out of Git.")
}
