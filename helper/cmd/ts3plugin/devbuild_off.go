//go:build !relaidev

package main

// Compilation de production : le mode dev n'est active que par le marqueur
// %APPDATA%\relai\dev_dir (voir devmode.go).
const devBuildEnabled = false
