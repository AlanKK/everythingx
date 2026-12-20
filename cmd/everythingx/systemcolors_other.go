//go:build !linux

package main

func loadSystemColors() *colorSet { return nil }

func watchSystemColors(func()) {}
