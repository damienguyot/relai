//go:build !relaidev

package main

import "testing"

func TestDevBuildTagDisabledByDefault(t *testing.T) {
	if devBuildEnabled {
		t.Fatal("build tag relaidev ne doit pas etre actif par defaut")
	}
}
