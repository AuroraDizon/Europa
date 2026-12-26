//go:build !windows && !linux

package main

import "errors"

var errNoCD = errors.New("Europa can't use CD drives on this system yet.")

func drives() []driveInfo                                                      { return nil }
func openDrive(string) (cdDrive, error)                                        { return nil, errNoCD }
func inDrive(string) blank                                                     { return blank{Problem: errNoCD.Error()} }
func eraseDisc(string) error                                                   { return errNoCD }
func eject(string) error                                                       { return errNoCD }
func burnDisc(string, []string, func(string, int, float64), func() bool) error { return errNoCD }
