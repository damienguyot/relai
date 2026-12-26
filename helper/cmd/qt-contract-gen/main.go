package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"relai/helper/internal/qtcontractgen"
)

func resolveRoot(root string) (string, error) {
	if root != "" {
		return filepath.Abs(root)
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if filepath.Base(wd) == "helper" {
		return filepath.Dir(wd), nil
	}
	return wd, nil
}

func main() {
	rootFlag := flag.String("root", "", "racine du depot (defaut: parent de helper)")
	check := flag.Bool("check", false, "verifie les fichiers generes sans les modifier")
	flag.Parse()
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *check {
		stale, err := qtcontractgen.Check(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "generation contrats:", err)
			os.Exit(1)
		}
		if len(stale) > 0 {
			fmt.Fprintln(os.Stderr, "Contrats Qt obsoletes :", strings.Join(stale, ", "))
			fmt.Fprintln(os.Stderr, "Lancer scripts\\relai.bat contracts puis commiter les fichiers generes.")
			os.Exit(1)
		}
		fmt.Println("Contrats Qt a jour.")
		return
	}
	if err := qtcontractgen.Write(root); err != nil {
		fmt.Fprintln(os.Stderr, "generation contrats:", err)
		os.Exit(1)
	}
	fmt.Println("Contrats Qt generes.")
}
