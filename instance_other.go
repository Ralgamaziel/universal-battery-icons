//go:build !windows

package main

func singleInstance() (release func(), ok bool) { return func() {}, true }
